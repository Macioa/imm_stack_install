/**
 * Payment checks: plans, and paying, refunding and canceling at Stripe and PayPal.
 *
 * They only ever run with test keys, so no money moves. A person has to log in to approve a PayPal
 * payment, so those checks stop at PayPal's page and at its answer to a cancel.
 *
 * @module test/lib/local/checks_payments
 * @example
 * ```js
 * import { PAYMENT_CHECKS } from "./checks_payments.mjs";
 * ```
 */
import { setTimeout as sleep } from "node:timers/promises";
import { signIn } from "../browser.mjs";
import { expectEqual } from "../checks.mjs";
import { PEOPLE } from "../seeds.mjs";
import { evidence } from "./evidence.mjs";
import { keysOf, needKeys } from "./keys.mjs";
import { runScript } from "./scripts.mjs";

const STRIPE_KEYS = keysOf("stripe", ["SECRET_KEY"]);
const PAYPAL_KEYS = keysOf("paypal", ["CLIENT_ID", "SECRET"]);

/** Runs fetch inside the UI, so the request carries the signed-in user like the app's own */
const call = (page, url, { method = "GET", body } = {}) =>
  page.evaluate(
    async ([address, options]) => {
      const response = await fetch(address, options),
        text = await response.text();
      return { status: response.status, body: text ? JSON.parse(text) : null };
    },
    [
      url,
      {
        method,
        credentials: "include",
        headers: { "content-type": "application/json" },
        ...(body ? { body: JSON.stringify(body) } : {}),
      },
    ],
  );

const accountId = async (page, auth, name) => {
  const { body } = await call(page, `${auth}/api/accounts`),
    list = Array.isArray(body) ? body : body.data,
    { id } = list.find((account) => account.name === name) || {};
  if (!id) throw new Error(`No account named ${name}`);
  return id;
};

const planNames = ({ body }) => body.data.subscriptions.map(({ plan }) => plan.name);

const planCheck = {
  area: "Payments",
  name: "Plans: an account's team plan covers its subaccount, and others are refused",
  run: async ({ page, newPage, auth, billing }) => {
    const _user = await signIn(page, PEOPLE.accountAdmin),
      east = await accountId(page, auth, "Acme East"),
      url = `${billing}/api/payments/entitlements?account_id=${east}`,
      covered = await call(page, url),
      plans = await call(page, `${billing}/api/payments/plans?account_id=${east}`),
      stranger = await newPage({}),
      _outsider = await signIn(stranger, PEOPLE.outsider),
      refused = await call(stranger, url);
    await stranger.context().close();
    expectEqual(planNames(covered).join(), "Team Monthly", "Acme East's plans");
    expectEqual(refused.status, 403, "Another account's user");
    await evidence(page, "Plans and who they cover", [
      ["Plan Acme pays for", "Team Monthly"],
      ["Acme East, a subaccount, has", planNames(covered).join()],
      ["A user from another account", `refused (${refused.status})`],
      ["Plans on offer", plans.body.data.subscription_plans.map(({ name }) => name).join(", ")],
    ]);
  },
};

/**
 * Each check sells a plan of its own, so one check's payment never covers for another's. Only an
 * app admin adds plans, on a page of their own; the account's admin then buys on the check's page.
 */
const addPlan = async ({ page, newPage, auth, billing }, { name, kind, account = "Acme" }) => {
  const _user = await signIn(page, PEOPLE.accountAdmin),
    account_id = await accountId(page, auth, account),
    office = await newPage({}),
    _admin = await signIn(office, PEOPLE.appAdmin),
    { status, body } = await call(office, `${billing}/api/payments/plans`, {
      method: "POST",
      body: { kind, account_id, plan: { name, price: "5.00", currency: "USD", coverage: "self" } },
    });
  await office.context().close();
  expectEqual(status, 201, "Adding a plan");
  return { account_id, plan_id: body.data.id };
};

const startCheckout = async (context, { provider, name, kind = "purchase", account }) => {
  const plan = await addPlan(context, { name, kind, account }),
    { status, body } = await call(context.page, `${context.billing}/api/payments/checkout`, {
      method: "POST",
      body: { ...plan, provider, plan_kind: kind },
    });
  if (status !== 201)
    throw new Error(`Checkout was refused: ${JSON.stringify(body).slice(0, 200)}`);
  return { ...body.data, account_id: plan.account_id };
};

/** Reading one payment asks the provider about it again; listing them only reads the database */
const readPayment = async ({ page, billing }, { id }) => {
  const { body } = await call(page, `${billing}/api/payments/${id}`);
  return body.data?.status || body.error;
};

const savedPayment = async ({ page, billing }, { id, account_id }) => {
  const { body } = await call(page, `${billing}/api/payments?account_id=${account_id}`);
  return body.data.find((payment) => payment.id === id).status;
};

const untilPaid = async (context, payment, tries = 20) => {
  const status = await readPayment(context, payment);
  if (status === "paid" || !tries) return status;
  await sleep(1500);
  return untilPaid(context, payment, tries - 1);
};

const hasPlan = async ({ page, billing }, { account_id }, name) => {
  const { body } = await call(
      page,
      `${billing}/api/payments/entitlements?account_id=${account_id}`,
    ),
    { subscriptions, purchases } = body.data;
  return [...subscriptions, ...purchases].some(({ plan }) => plan.name === name) ? "yes" : "no";
};

/**
 * Stripe's published test card: no real card works with a test key, and no money moves. The form
 * is in a frame, its fields appear once Card is picked, and saving the card needs a phone number.
 */
const payWithTestCard = async (page) => {
  const form = page.locator(".__PrivateStripeElement iframe").first().contentFrame(),
    saveCard = form.locator("[name=linkOptIn]"),
    postalCode = form.locator("[name=postalCode]");
  await form.getByText("Card", { exact: true }).first().click();
  await form.locator("[name=number]").fill("4242 4242 4242 4242");
  await form.locator("[name=expiry]").fill("12 / 40");
  await form.locator("[name=cvc]").fill("123");
  await form.locator("[name=name]").fill("Test Person");
  if (await postalCode.count()) await postalCode.fill("60601");
  if (await saveCard.count()) await saveCard.uncheck({ force: true });
  await form.locator("[name=linkMobilePhone]").waitFor({ state: "hidden" });
  await form.getByRole("button", { name: /^(Pay|Subscribe)$/ }).click();
};

/** Pays on Stripe's page and comes back to the app, which has not asked Stripe about it yet */
const buyAtStripe = async (context, options) => {
  const { page, uiUrl } = context,
    payment = await startCheckout(context, { provider: "stripe", ...options });
  await page.goto(payment.checkout_url);
  await payWithTestCard(page);
  await page.waitForURL((url) => url.href.startsWith(uiUrl), { timeout: 60_000 });
  return payment;
};

const payAtStripe = async (context, options) => {
  const payment = await buyAtStripe(context, options);
  expectEqual(await untilPaid(context, payment), "paid", "The payment");
  expectEqual(await hasPlan(context, payment, options.name), "yes", "The account has the plan");
  return payment;
};

const onPayment = ({ env }, script, { id }) => runScript(script, { ...env, PAYMENT_ID: id });

const onlyTestKeys = (provider, wanted) => (context) => {
  const missing = needKeys(wanted)(context),
    live = context.keyAnswers[provider] === "live";
  return (
    missing || (live ? "Infisical has a live key; this check only runs with a test key" : null)
  );
};

/** Outside Acme: an account that a plan above it covers can't buy a subscription of its own */
const PERSONAL_ACCOUNT = PEOPLE.accountAdmin.split("@")[0];

const stripeChecks = [
  {
    name: "Stripe: a test card pays for a plan",
    run: async (context) => {
      const _payment = await payAtStripe(context, { name: "Test purchase" });
      await evidence(context.page, "Stripe test payment", [
        ["Plan", "Test purchase, $5.00"],
        ["Card", "Stripe's test card"],
        ["Payment", "paid"],
        ["Acme has the plan", "yes"],
      ]);
    },
  },
  {
    name: "Stripe: a refund ends the plan, and it stays refunded when read again",
    run: async (context) => {
      const name = "Test refund",
        payment = await payAtStripe(context, { name }),
        { status } = await onPayment(context, "stripe_refund", payment);
      expectEqual(status, "refunded", "The refund");
      expectEqual(await readPayment(context, payment), "refunded", "The payment, read again");
      expectEqual(await hasPlan(context, payment, name), "no", "Acme still has the plan");
      await evidence(context.page, "Stripe test refund", [
        ["Refund", status],
        ["The payment, read again from Stripe", "refunded"],
        ["Acme still has the plan", "no"],
      ]);
    },
  },
  {
    name: "Stripe: a canceled subscription lasts until its paid period ends",
    run: async (context) => {
      const name = "Test subscription",
        account = PERSONAL_ACCOUNT,
        payment = await payAtStripe(context, { name, kind: "subscription", account }),
        { ends } = await onPayment(context, "stripe_cancel", payment);
      expectEqual(ends, "with its paid period", "The subscription ends");
      expectEqual(await hasPlan(context, payment, name), "yes", `${account} still has the plan`);
      await evidence(context.page, "Stripe test cancel", [
        ["The subscription ends", ends],
        [`${account} still has the plan`, "yes"],
      ]);
    },
  },
  {
    name: "Stripe: a signed webhook marks a payment paid, and a forged one is refused",
    wanted: keysOf("stripe", ["SECRET_KEY", "WEBHOOK_SECRET"]),
    run: async (context) => {
      const payment = await buyAtStripe(context, { name: "Test webhook" }),
        before = await savedPayment(context, payment),
        { forged, after_forged, signed } = await onPayment(context, "stripe_webhook", payment),
        after = await savedPayment(context, payment);
      expectEqual(before, "pending", "The payment before the webhook");
      expectEqual(forged, "400", "The answer to a forged webhook");
      expectEqual(after_forged, "pending", "The payment after a forged webhook");
      expectEqual(signed, "200", "The answer to a signed webhook");
      expectEqual(after, "paid", "The payment after a signed webhook");
      await evidence(context.page, "Stripe webhook", [
        ["Payment before", before],
        ["A forged webhook", `refused (${forged}), still ${after_forged}`],
        ["A signed webhook", `accepted (${signed})`],
        ["Payment after", after],
      ]);
    },
  },
].map(({ wanted = STRIPE_KEYS, ...check }) => ({
  area: "Payments",
  needs: onlyTestKeys("stripe", wanted),
  ...check,
}));

/** PayPal's sandbox is slow at times: only a timeout is asked again */
const askPayPal = async (env, tries = 2) => {
  const { answer } = await runScript("paypal_cancel", env);
  return tries && answer.endsWith("timeout") ? askPayPal(env, tries - 1) : answer;
};

const paypalChecks = [
  {
    name: "PayPal: opens the sandbox checkout",
    run: async (context) => {
      const { page } = context,
        { checkout_url } = await startCheckout(context, {
          provider: "paypal",
          name: "Test PayPal",
        });
      await page.goto(checkout_url);
      await page.waitForURL(/sandbox\.paypal\.com/);
      await page.locator("#email, #login_email, input[type=email]").first().waitFor();
    },
  },
  {
    name: "PayPal: canceling a subscription asks PayPal",
    run: async ({ page, env }) => {
      const answer = await askPayPal(env);
      expectEqual(answer, "404", "PayPal's answer about a made-up subscription");
      await evidence(page, "PayPal test cancel", [
        ["Subscription", "a made-up one"],
        ["PayPal's answer", `not found (${answer})`],
      ]);
    },
  },
].map((check) => ({
  area: "Payments",
  needs: onlyTestKeys("paypal", PAYPAL_KEYS),
  ...check,
}));

const PAYMENT_CHECKS = [planCheck, ...stripeChecks, ...paypalChecks];

export { PAYMENT_CHECKS };
