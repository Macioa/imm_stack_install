/**
 * What both suites do around their checks: install packages, find ports, time setup steps.
 * Uses only Node's own modules, because it runs before the test's packages are installed.
 *
 * @module test/lib/setup
 * @example
 * ```js
 * import { installPackages, freePort, timedStep } from "./setup.mjs";
 * installPackages();
 * const step = timedStep([]);
 * await step("Find a port", () => freePort(4700));
 * ```
 */
import { spawnSync } from "node:child_process";
import { existsSync, mkdirSync, rmSync } from "node:fs";
import { createServer } from "node:net";
import { join } from "node:path";
import { HOME_DIR, LOGS_DIR, SHOTS_DIR, TEST_DIR } from "./paths.mjs";

const say = (text) => process.stdout.write(`${text}\n`);

/** The only step before the other modules can load; npm is a batch file on Windows */
const installPackages = () => {
  if (existsSync(join(TEST_DIR, "node_modules", "playwright"))) return;
  say("Installing the test's packages");
  const { status } = spawnSync("npm install --no-fund --no-audit", {
    cwd: TEST_DIR,
    shell: true,
    stdio: "inherit",
  });
  if (status !== 0) throw new Error("npm install failed in test/");
};

const isFree = (port) =>
  new Promise((resolve) => {
    const server = createServer();
    server.once("error", () => resolve(false));
    server.listen(port, () => server.close(() => resolve(true)));
  });

const freePort = async (port) => ((await isFree(port)) ? port : freePort(port + 1));

const cleanOutput = ({ keep = false } = {}) => {
  if (!keep) [LOGS_DIR, SHOTS_DIR].forEach((dir) => rmSync(dir, { recursive: true, force: true }));
  [SHOTS_DIR, LOGS_DIR, HOME_DIR].forEach((dir) => mkdirSync(dir, { recursive: true }));
};

/** Runs a setup step, keeping its time and note (or error) for the report */
const timedStep = (setup) => async (name, action) => {
  const began = Date.now(),
    record = (details) => setup.push({ name, seconds: (Date.now() - began) / 1000, ...details });
  say(`- ${name}`);
  try {
    const result = await action();
    record({ note: typeof result === "string" ? result : "" });
    return result;
  } catch (error) {
    record({ error: error.message.split("\n")[0] });
    throw error;
  }
};

const outcome = ({ passed, warning }) => {
  switch (true) {
    case passed:
      return "pass";
    case !!warning:
      return "warn";
    default:
      return "FAIL";
  }
};

const sayCheck = (check) =>
  say(`    ${outcome(check)}  ${check.name}${check.warning ? ` (${check.error})` : ""}`);

const sayCommand = ({ seconds, command }) => say(`    ${seconds.toFixed(1)} s  ${command}`);

export { say, sayCheck, sayCommand, installPackages, isFree, freePort, cleanOutput, timedStep };
