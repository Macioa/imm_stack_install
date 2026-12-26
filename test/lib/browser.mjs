/**
 * Playwright helpers: a fresh signed-out window per check, signing in, and webp screenshots.
 *
 * Playwright only writes png and jpeg, so the webp comes from Chromium itself.
 *
 * @module test/lib/browser
 * @example
 * ```js
 * import { openBrowser, signIn, screenshot } from "./browser.mjs";
 * const { newPage, close } = await openBrowser(uiUrl);
 * ```
 */
import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { run } from "./exec.mjs";
import { BROWSERS_DIR, TEST_DIR } from "./paths.mjs";
import { PASSWORD } from "./seeds.mjs";

/** Generous, so a busy computer is slow and not wrong; popups have it too */
const TIMEOUT = 45_000;
const VIEWPORT = { width: 1280, height: 900 };

/** A bare container also needs Chromium's system libraries, which only root can install */
const needsSystemLibraries = () => process.platform === "linux" && process.getuid() === 0;

const installBrowser = async () => {
  const cli = join(TEST_DIR, "node_modules", "playwright", "cli.js"),
    extra = needsSystemLibraries() ? ["--with-deps"] : [];
  await run(process.execPath, [cli, "install", ...extra, "--only-shell", "chromium"], {
    shell: false,
    log: "browser_install",
  });
  return "Chromium";
};

/** A check with blank: true gets an empty window, because it is not about the UI */
const openBrowser = async (uiUrl) => {
  process.env.PLAYWRIGHT_BROWSERS_PATH = BROWSERS_DIR;
  const { chromium } = await import("playwright"),
    browser = await chromium.launch({
      args: needsSystemLibraries() ? ["--no-sandbox"] : [],
    }),
    newPage = async ({ blank = false } = {}) => {
      const context = await browser.newContext({ viewport: VIEWPORT }),
        _timeout = context.setDefaultTimeout(TIMEOUT),
        page = await context.newPage();
      if (blank) return page;
      await page.goto(uiUrl);
      await page.getByTestId("announcement").waitFor();
      return page;
    };
  return { newPage, close: () => browser.close() };
};

const screenshot = async (page, file) => {
  const session = await page.context().newCDPSession(page),
    { data } = await session.send("Page.captureScreenshot", { format: "webp", quality: 85 });
  writeFileSync(file, Buffer.from(data, "base64"));
  return session.detach();
};

const openMenu = async (page, item) => {
  await page.locator(".user-menu-trigger").click();
  await page.locator(".user-menu-dropdown").getByText(item, { exact: true }).click();
};

const signedIn = (page) => page.locator(".user-menu-avatar.signed-in").waitFor();

/** A dialog's items move while it zooms open, so a click before the end can miss them */
const dialogOpened = (page, dialog) =>
  page.locator(`${dialog} .ant-modal:not([class*="ant-zoom"])`).waitFor();

const signInOpened = (page) =>
  page
    .locator('.ant-modal:not([class*="ant-zoom"])', { has: page.getByPlaceholder("Password") })
    .waitFor();

/** Signs in through the UI, then reloads so every panel loads as that user */
const signIn = async (page, email) => {
  await openMenu(page, "Sign In");
  await signInOpened(page);
  await page.getByPlaceholder("Email").fill(email);
  await page.getByPlaceholder("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign In", exact: true }).click();
  await signedIn(page);
  await page.reload();
  await signedIn(page);
};

/** Opens Profile at one of its panels */
const openProfile = async (page, item, panel) => {
  await openMenu(page, "Profile");
  await dialogOpened(page, ".account-modal");
  await page.locator(".account-nav").getByText(item, { exact: true }).click();
  await page.getByTestId(`account-panel-${panel}`).waitFor();
  return page.getByTestId(`account-panel-${panel}`);
};

export { installBrowser, openBrowser, screenshot, openMenu, signIn, signedIn, openProfile };
