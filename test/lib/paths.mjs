/**
 * Every folder the test run uses. All of them are inside test/, so a run changes nothing else.
 * The installer keeps its bundle and settings in BUNDLE_DIR (IMM_STACK_HOME), which both suites share.
 * The local suite (lib/local/suite.mjs sets E2E_SUITE) keeps its own project, home and output.
 *
 * @module test/lib/paths
 * @example
 * ```js
 * import { PROJECT_DIR, OUTPUT_DIR } from "./paths.mjs";
 * ```
 */
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const TEST_DIR = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const REPO_DIR = resolve(TEST_DIR, "..");
const SUITE = process.env.E2E_SUITE || "";
const OUTPUT_DIR = join(TEST_DIR, "output", SUITE);
const SHOTS_DIR = join(OUTPUT_DIR, "screenshots");
const LOGS_DIR = join(OUTPUT_DIR, "logs");
const SHARED_DIR = join(TEST_DIR, ".work");
const WORK_DIR = join(SHARED_DIR, SUITE);
const HOME_DIR = join(WORK_DIR, "home");
const BUNDLE_DIR = join(SHARED_DIR, "bundle");
const TOOL_DIR = join(WORK_DIR, "tool");
const BROWSERS_DIR = join(SHARED_DIR, "browsers");
const APP = "sample";
const PROJECT_DIR = join(WORK_DIR, `${APP}_umbrella`);

export {
  TEST_DIR,
  REPO_DIR,
  OUTPUT_DIR,
  SHOTS_DIR,
  LOGS_DIR,
  WORK_DIR,
  HOME_DIR,
  BUNDLE_DIR,
  TOOL_DIR,
  BROWSERS_DIR,
  APP,
  PROJECT_DIR,
};
