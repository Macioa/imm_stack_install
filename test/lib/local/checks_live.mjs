/**
 * Checks of keys and settings: the local Infisical, the sign-in providers and the local inbox.
 * The payment checks run with them, from checks_payments.mjs.
 *
 * A provider without keys is shown as a "No key" warning. Providers block
 * automated sign-ins, so a check stops at the provider's own page and then asks the provider
 * whether it knows the app's keys.
 *
 * @module test/lib/local/checks_live
 * @example
 * ```js
 * import { LIVE_CHECKS } from "./checks_live.mjs";
 * ```
 */
import { setTimeout as sleep } from "node:timers/promises";
import { openMenu } from "../browser.mjs";
import { expectEqual } from "../checks.mjs";
import { PROVIDERS } from "../oauth.mjs";
import { PEOPLE } from "../seeds.mjs";
import { PAYMENT_CHECKS } from "./checks_payments.mjs";
import { evidence } from "./evidence.mjs";
import { keysOf, needKeys } from "./keys.mjs";
import { runScript } from "./scripts.mjs";

/** What each provider's own sign-in page shows once it has accepted the app */
const SIGN_IN_PAGES = {
  google: {
    host: "accounts.google.com",
    field: "input[name=identifier], input[name=Email], input[type=email]",
  },
  github: { host: "github.com", field: "#login_field" },
  microsoft: { host: "login.microsoftonline.com", field: "input[name=loginfmt]" },
  discord: { host: "discord.com", field: "input[name=email]" },
  linkedin: { host: "www.linkedin.com", field: "#username" },
  x: { host: "x.com", field: "input[name=text], [data-testid=OAuth_Consent_Button]" },
  facebook: { host: "www.facebook.com", field: "#email" },
};

const BAD_KEYS = [
  "invalid_client",
  "incorrect_client_credentials",
  "unauthorized_client",
  "no answer",
];

const providerKeys = (provider) => keysOf(provider, ["CLIENT_ID", "CLIENT_SECRET"]);

const configured = ({ names }) =>
  Object.keys(PROVIDERS).filter((provider) => !needKeys(providerKeys(provider))({ names }));

const labels = (providers) => providers.map((provider) => PROVIDERS[provider].label);

const infisicalChecks = [
  {
    area: "Infisical",
    name: "Infisical: the app reads its settings from it",
    blank: true,
    run: async ({ page, env, setting }) => {
      const { setting: found } = await runScript("infisical", env);
      expectEqual(found, setting, "The setting saved in Infisical");
      await evidence(page, "Infisical", [
        ["Server", env.INFISICAL_SITE_URL],
        ["Saved there and read by the app", found],
      ]);
    },
  },
  {
    area: "Live keys",
    name: "Infisical: only providers with keys there are offered",
    needs: ({ names }) =>
      configured({ names }).length ? null : "No key: none for sign-in in Infisical",
    run: async ({ page, auth, names }) => {
      const response = await page.request.get(`${auth}/api/oauth/providers`),
        { data } = await response.json(),
        want = labels(configured({ names }));
      expectEqual(data.map(({ label }) => label).join(), want.join(), "Providers offered");
      await openMenu(page, "Sign In");
      await page.getByRole("button", { name: `Continue with ${want.at(-1)}` }).waitFor();
      expectEqual(
        await page.getByRole("button", { name: /^Continue with/ }).count(),
        want.length,
        "Sign-in buttons",
      );
    },
  },
];

const opensProvider = (provider) => {
  const { label } = PROVIDERS[provider],
    { host, field } = SIGN_IN_PAGES[provider];
  return {
    area: "Live keys",
    name: `${label}: opens its real sign-in page and knows the app's keys`,
    needs: needKeys(providerKeys(provider)),
    run: async ({ page, keyAnswers }) => {
      const answer = keyAnswers[provider] || "no answer",
        _menu = await openMenu(page, "Sign In"),
        [popup] = await Promise.all([
          page.waitForEvent("popup"),
          page.getByRole("button", { name: `Continue with ${label}` }).click(),
        ]);
      await popup.waitForURL((url) => url.host === host || url.host.endsWith(`.${host}`));
      await popup.locator(field).first().waitFor();
      if (BAD_KEYS.includes(answer)) throw new Error(`${label} refused the app's keys: ${answer}`);
      return popup;
    },
  };
};

const inbox = async ({ page, mailpit }, email, tries = 20) => {
  const response = await page.request.get(
      `${mailpit}/api/v1/search?query=${encodeURIComponent(`to:${email}`)}`,
    ),
    { messages } = await response.json();
  if (messages.length) return messages[0];
  if (!tries) throw new Error(`No email for ${email} in the local inbox`);
  await sleep(1000);
  return inbox({ page, mailpit }, email, tries - 1);
};

const openEmail = async ({ page, mailpit }, { ID, Subject }) => {
  await page.goto(`${mailpit}/view/${ID}`);
  await page.getByText(Subject).first().waitFor();
};

const emailCheck = {
  area: "Email",
  name: "Mailpit: a password reset email arrives in the local inbox",
  run: async (context) => {
    const { page } = context;
    await openMenu(page, "Sign In");
    await page.getByText("Forgot password?").click();
    await page.getByPlaceholder("Email").fill(PEOPLE.member);
    await page.getByRole("button", { name: "Email me a reset link" }).click();
    await page.getByText("Check your email").waitFor();
    await openEmail(context, await inbox(context, PEOPLE.member));
  },
};

const LIVE_CHECKS = [
  ...infisicalChecks,
  ...Object.keys(PROVIDERS).map(opensProvider),
  ...PAYMENT_CHECKS,
  emailCheck,
];

export { LIVE_CHECKS, configured };
