/**
 * Installs the published dependency bundle with the installer itself, into the test's own tool
 * folder: the toolchain, the Elixir and pnpm packages and the project -init copies.
 *
 * Set IMM_STACK_BUNDLE_URL to install another bundle, such as file:///C:/repo/dist.
 *
 * @module test/lib/bundle
 * @example
 * ```js
 * import { installBundle } from "./bundle.mjs";
 * await installBundle();
 * await installBundle({ mobile: true });
 * ```
 */
import { mkdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { BUNDLE_DIR, HOME_DIR, TEST_DIR } from "./paths.mjs";
import { runTool } from "./tool.mjs";

const INSTALL_TIME = 60 * 60_000;

/** -install also sets up the coding agents it finds; these keep it out of the person's own */
const TEST_AGENTS = { CLAUDE_CONFIG_DIR: join(HOME_DIR, ".claude") };

/** Yes to "Install tools for mobile development?"; no answer means no */
const answers = (mobile) => (mobile ? "y\n" : "");

/** Without an agent -install first asks for its folder, which would take the mobile answer */
const addTestAgent = () => mkdirSync(TEST_AGENTS.CLAUDE_CONFIG_DIR, { recursive: true });

/** Downloads nothing when the published bundle is already installed */
const installBundle = async ({ mobile = false } = {}) => {
  if (mobile) addTestAgent();
  const _installed = await runTool("install", [], {
      cwd: TEST_DIR,
      env: { IMM_STACK_NO_BROWSER: "1", ...TEST_AGENTS },
      input: answers(mobile),
      log: "install",
      timeout: INSTALL_TIME,
    }),
    { toolchain } = JSON.parse(readFileSync(join(BUNDLE_DIR, "bundle.json"), "utf8"));
  return `toolchain ${toolchain}${mobile ? ", with the mobile tools" : ""}`;
};

export { installBundle };
