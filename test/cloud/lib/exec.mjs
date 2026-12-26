/**
 * Runs programs with their output in output/logs, and waits for things that take a while.
 *
 * @module test/cloud/lib/exec
 * @example
 * ```js
 * import { run, waitFor } from "./exec.mjs";
 * const version = await run("docker", ["--version"], { log: "docker" });
 * await waitFor("the API", () => fetch(url).then(({ ok }) => ok));
 * ```
 */
import { spawn } from "node:child_process";
import { appendFileSync, mkdirSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import { fileURLToPath } from "node:url";

const TEST_DIR = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const REPO_DIR = resolve(TEST_DIR, "../..");
const WORK_DIR = join(TEST_DIR, ".work");
const OUTPUT_DIR = join(TEST_DIR, "output");
const LOGS_DIR = join(OUTPUT_DIR, "logs");

mkdirSync(LOGS_DIR, { recursive: true });
mkdirSync(WORK_DIR, { recursive: true });

const isWindows = process.platform === "win32";

/** Windows starts .bat and .cmd files only through a shell */
const needsShell = (command) => isWindows && ["mix", "npm"].includes(command);

const lastLines = (text, count = 25) => text.trimEnd().split("\n").slice(-count).join("\n");

const start = (command, args, { cwd = TEST_DIR, env = {}, log = command, input = "" } = {}) => {
  const file = join(LOGS_DIR, `${log}.log`),
    child = spawn(command, args, {
      cwd,
      env: { ...process.env, ...env },
      shell: needsShell(command),
    }),
    keep = (chunk) => appendFileSync(file, chunk);
  appendFileSync(file, `\n$ ${command} ${args[0] || ""}\n`);
  child.stdout.on("data", keep);
  child.stderr.on("data", keep);
  child.stdin.on("error", () => null);
  child.stdin.end(input);
  return { child, file };
};

/** Resolves with what the program printed; rejects with the end of it when the program fails */
const run = (command, args, { timeout = 10 * 60_000, ...options } = {}) =>
  new Promise((done, fail) => {
    const { child } = start(command, args, options),
      printed = [],
      problems = [],
      timer = setTimeout(() => child.kill(), timeout);
    child.stdout.on("data", (chunk) => printed.push(chunk));
    child.stderr.on("data", (chunk) => problems.push(chunk));
    child.on("error", fail);
    child.on("close", (code) => {
      const output = Buffer.concat(printed).toString(),
        errors = Buffer.concat(problems).toString();
      clearTimeout(timer);
      if (code === 0) return done(output.trim());
      return fail(
        new Error(`${command} ${args[0]} failed (${code})\n${lastLines(output + errors)}`),
      );
    });
  });

const docker = (args, options) => run("docker", args, { log: "docker", ...options });

const attempt = (action) =>
  Promise.resolve()
    .then(action)
    .catch(() => null);

/** Asks once a second until the answer is truthy, and returns it */
const waitFor = async (what, ask, seconds = 60) => {
  const began = Date.now(),
    answer = await attempt(ask);
  if (answer) return answer;
  if (seconds <= 0) throw new Error(`Waited for ${what}, which did not happen`);
  await sleep(1000);
  return waitFor(what, ask, seconds - (Date.now() - began) / 1000);
};

export {
  TEST_DIR,
  REPO_DIR,
  WORK_DIR,
  OUTPUT_DIR,
  isWindows,
  start,
  run,
  docker,
  attempt,
  waitFor,
};
