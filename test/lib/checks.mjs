/**
 * What the run proves in the browser. Each check starts signed out and leaves the page showing
 * its result; a check that throws has failed.
 *
 * @module test/lib/checks
 * @example
 * ```js
 * import { runChecks } from "./checks.mjs";
 * const results = await runChecks("public", { newPage, api, auth });
 * ```
 */
import { openMenu, openProfile, signIn, signedIn } from "./browser.mjs";
import { PROVIDERS } from "./oauth.mjs";
import { runCheckList } from "./run_checks.mjs";
import { PASSWORD, PEOPLE } from "./seeds.mjs";

const panel = (page, entity) => page.getByTestId(entity);

const show = (locator) => locator.evaluate((node) => node.scrollIntoView({ block: "start" }));

const row = (page, entity, text) =>
  panel(page, entity).locator(".styled-list-item", { hasText: text }).first();

/** Fills an entity's form and waits for the new row to be listed */
const create = async (page, entity, fields) => {
  const form = panel(page, entity).locator("form"),
    [title] = Object.values(fields);
  await Object.entries(fields).reduce(
    (earlier, [name, value]) =>
      earlier.then(() => form.locator(`[name="${name}"]`).fill(String(value))),
    Promise.resolve(),
  );
  await form.locator("button[type=submit]").click();
  await row(page, entity, title).waitFor();
  await show(panel(page, entity));
};

const status = async (page, api, path) => {
  const response = await page.request.get(`${api}/api/${path}`);
  return response.status();
};

const expectEqual = (got, want, what) => {
  if (got !== want) throw new Error(`${what}: expected ${want}, got ${got}`);
};

const expectMissing = async (page, entity, text) =>
  expectEqual(await row(page, entity, text).count(), 0, `"${text}" in the ${entity} list`);

/** An account's row in Profile > Accounts; its name cell also says which one is current */
const accountRow = (page, accounts, name) =>
  accounts.locator("tr", {
    has: page.locator(".account-tree-cell", { hasText: new RegExp(`^${name}(current)?$`) }),
  });

/** Switches account in Profile > Accounts, unless it is the current one; then closes Profile */
const workIn = async (page, account) => {
  const accounts = await openProfile(page, "Accounts", "accounts"),
    line = accountRow(page, accounts, account),
    button = line.getByRole("button", { name: "Work here" });
  await line.waitFor();
  if (await button.count()) await Promise.all([page.waitForEvent("load"), button.click()]);
  else await page.reload();
  return signedIn(page);
};

const entityChecks = [
  {
    area: "Entities",
    name: "No auth: anyone can add and read, signed out",
    stage: "public",
    run: async ({ page }) => {
      await create(page, "announcement", { title: "Added signed out", body: "No account needed" });
      await page.reload();
      await row(page, "announcement", "Added signed out").waitFor();
      await show(panel(page, "announcement"));
    },
  },
  {
    area: "Entities",
    name: "No access tag, after adding sign-in: any signed-in user can add and read",
    run: async ({ page, api }) => {
      expectEqual(await status(page, api, "announcement"), 401, "Reading signed out");
      await signIn(page, PEOPLE.outsider);
      await create(page, "announcement", { title: "Added signed in", body: "No tag needed" });
      await row(page, "announcement", "Welcome").waitFor();
    },
  },
  {
    area: "Entities",
    name: "Auth: refused when signed out",
    run: async ({ page, api }) => {
      expectEqual(await status(page, api, "report"), 401, "Reading reports signed out");
      await expectMissing(page, "report", "Yearly report");
      await show(panel(page, "report"));
    },
  },
  {
    area: "Entities",
    name: "Auth: works with the reports access tag",
    run: async ({ page }) => {
      await signIn(page, PEOPLE.member);
      await create(page, "report", { title: "Added by a member", body: "Has the reports tag" });
      await row(page, "report", "Yearly report").waitFor();
    },
  },
  {
    area: "Entities",
    name: "Auth: refused without the access tag",
    run: async ({ page, api }) => {
      await signIn(page, PEOPLE.outsider);
      expectEqual(await status(page, api, "report"), 403, "Reading reports without the tag");
      await expectMissing(page, "report", "Yearly report");
      await show(panel(page, "report"));
    },
  },
  {
    area: "Entities",
    name: "Owned: an account sees and adds its own rows",
    run: async ({ page }) => {
      await signIn(page, PEOPLE.accountAdmin);
      await workIn(page, "Acme");
      await create(page, "invoice", { customer: "Added in Acme", amount: 42 });
      await row(page, "invoice", "Acme customer").waitFor();
      await expectMissing(page, "invoice", "Globex customer");
    },
  },
  {
    area: "Entities",
    name: "Owned: another account cannot see them",
    run: async ({ page }) => {
      await signIn(page, PEOPLE.outsider);
      await workIn(page, "Globex");
      await row(page, "invoice", "Globex customer").waitFor();
      await expectMissing(page, "invoice", "Acme customer");
      await show(panel(page, "invoice"));
    },
  },
];

const seedChecks = [
  {
    area: "Users and accounts",
    name: "User: signs in",
    run: async ({ page }) => {
      await signIn(page, PEOPLE.member);
      const overview = await openProfile(page, "Overview", "overview");
      await overview.getByText(PEOPLE.member).first().waitFor();
    },
  },
  {
    area: "Users and accounts",
    name: "Accounts and subaccounts: shown as a tree",
    run: async ({ page }) => {
      await signIn(page, PEOPLE.accountAdmin);
      const accounts = await openProfile(page, "Accounts", "accounts"),
        support = accountRow(page, accounts, "Acme East Support");
      await support.getByText("Acme East", { exact: true }).waitFor();
    },
  },
  {
    area: "Users and accounts",
    name: "Subaccounts: rows are kept apart",
    run: async ({ page }) => {
      await signIn(page, PEOPLE.accountAdmin);
      await workIn(page, "Acme East");
      await row(page, "invoice", "Acme East customer").waitFor();
      await expectMissing(page, "invoice", "Added in Acme");
      await show(panel(page, "invoice"));
    },
  },
  {
    area: "Users and accounts",
    name: "Account admin: manages access",
    run: async ({ page }) => {
      await signIn(page, PEOPLE.secondAccountAdmin);
      await workIn(page, "Acme");
      const access = await openProfile(page, "Access", "access");
      await access.getByText("account_admin").first().waitFor();
    },
  },
  {
    area: "Users and accounts",
    name: "Account member: sees the team, cannot manage access",
    run: async ({ page }) => {
      await signIn(page, PEOPLE.member);
      await workIn(page, "Acme");
      const team = await openProfile(page, "Team", "team");
      await team.getByText(PEOPLE.accountAdmin).first().waitFor();
      expectEqual(
        await page.locator(".account-nav").getByText("Access", { exact: true }).count(),
        0,
        "Access menu items for a member",
      );
    },
  },
  {
    area: "Users and accounts",
    name: "App admin: opens the admin page",
    run: async ({ page, auth }) => {
      await openAdmin(page, auth, PEOPLE.secondAppAdmin);
      await page.getByText(`Signed in as ${PEOPLE.secondAppAdmin}`).waitFor();
      await page.locator("#admin-user-search input").fill("example.com");
      await page.getByRole("cell", { name: PEOPLE.member, exact: true }).waitFor();
    },
  },
  {
    area: "Users and accounts",
    name: "App admin page: refused to other users",
    run: async ({ page, auth }) => {
      await openAdmin(page, auth, PEOPLE.accountAdmin);
      expectEqual(await status(page, auth, "accounts"), 200, "Being signed in");
      await page.reload();
      await page.getByText("This tab needs the admin tag").waitFor();
      expectEqual(await page.locator("#admin-user-search").count(), 0, "Admin search boxes");
    },
  },
];

/** The admin page has its own sign-in form */
const openAdmin = async (page, auth, email) => {
  await page.goto(`${auth}/dev/dashboard/admin`);
  const form = page.locator("#admin-sign-in form"),
    answered = page.waitForResponse((response) => response.url().endsWith("/api/users/log_in"));
  await form.locator("[name=email]").fill(email);
  await form.locator("[name=password]").fill(PASSWORD);
  await form.getByRole("button", { name: "Sign in" }).click();
  expectEqual((await answered).status(), 200, "Signing in");
};

const useProvider = async (page, label) => {
  await openMenu(page, "Sign In");
  const popup = page.waitForEvent("popup");
  await page.getByRole("button", { name: `Continue with ${label}` }).click();
  await (await popup).locator("#allow").click();
};

const closeRecoveryCodes = async (page) => {
  await page
    .getByText(/recovery codes/i)
    .first()
    .waitFor();
  await page.reload();
  await signedIn(page);
};

/** Signs up with the provider, signs out, then signs in again to the same user */
const oauthCheck = (provider) => {
  const { label } = PROVIDERS[provider];
  return {
    area: "OAuth",
    name: `${label}: signs up, then signs in again`,
    run: async ({ page }) => {
      await useProvider(page, label);
      await page.getByRole("button", { name: "Create account" }).click();
      await closeRecoveryCodes(page);
      await openMenu(page, "Sign Out");
      await page.locator(".user-menu-avatar.signed-out").waitFor();
      await useProvider(page, label);
      await signedIn(page);
      const connected = await openProfile(page, "Connected accounts", "connected-accounts");
      await connected.getByText(`${provider}.user@example.com`).waitFor();
    },
  };
};

const queueCheck = ({ queue, name }) => ({
  area: "Queues and workers",
  name,
  run: async ({ page }) => {
    await signIn(page, PEOPLE.member);
    await panel(page, "queues")
      .getByRole("button", { name: `Send to ${queue}` })
      .click();
    await row(page, "announcement", `Made by the ${queue} worker`).waitFor();
    await show(panel(page, "announcement"));
  },
});

const CHECKS = [
  ...entityChecks,
  ...seedChecks,
  ...Object.keys(PROVIDERS).map(oauthCheck),
  queueCheck({ queue: "jobs", name: "Queue: its worker runs the job" }),
  queueCheck({ queue: "news", name: "Pub-sub: its worker gets the message" }),
];

const runChecks = (stage, context) =>
  runCheckList(
    CHECKS,
    CHECKS.filter((check) => (check.stage || "auth") === stage),
    context,
  );

export { CHECKS, runChecks, create, expectEqual, expectMissing, panel, row, show, status, workIn };
