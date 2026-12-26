/**
 * Runs programs with the bundle's toolchain first on PATH and the run's own home folder.
 *
 * CI is "false" even on GitHub, where pnpm would otherwise refuse to update a lockfile: the
 * commands are tested the way a person runs them.
 *
 * Windows names the variable Path, so the existing key is reused. Windows batch files (mix.bat)
 * only start through a shell, so their arguments are quoted.
 *
 * @module test/lib/exec
 * @example
 * ```js
 * import { run } from "./exec.mjs";
 * await run("mix", ["ecto.migrate"], { cwd: PROJECT_DIR, log: "migrate" });
 * ```
 */
import { spawn, spawnSync } from "node:child_process";
import { createWriteStream, readFileSync, writeFileSync } from "node:fs";
import { delimiter, join, parse } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import { BROWSERS_DIR, BUNDLE_DIR, HOME_DIR, LOGS_DIR } from "./paths.mjs";

const isWindows = process.platform === "win32";

const toolchain = (...parts) => join(BUNDLE_DIR, "toolchain", ...parts);

const BINS = [
  toolchain("erlang", "bin"),
  toolchain("elixir", "bin"),
  isWindows ? toolchain("node") : toolchain("node", "bin"),
  toolchain("bin"),
  toolchain("pnpm"),
  toolchain("agentsync", "node_modules", ".bin"),
];

const PATH_KEY = Object.keys(process.env).find((key) => key.toUpperCase() === "PATH") || "PATH";

/** Erlang on Windows finds the home folder by drive and path, not by USERPROFILE */
const windowsHome = (home) => {
  const { root } = parse(home);
  return { HOMEDRIVE: root.slice(0, 2), HOMEPATH: home.slice(2) };
};

const runEnv = (extra = {}) => ({
  ...process.env,
  [PATH_KEY]: [...BINS, process.env[PATH_KEY]].join(delimiter),
  HOME: HOME_DIR,
  USERPROFILE: HOME_DIR,
  ...(isWindows ? windowsHome(HOME_DIR) : {}),
  IMM_STACK_HOME: BUNDLE_DIR,
  HEX_HOME: join(BUNDLE_DIR, "hex"),
  MIX_HOME: join(BUNDLE_DIR, "mix"),
  PLAYWRIGHT_BROWSERS_PATH: BROWSERS_DIR,
  pnpm_config_store_dir: join(BUNDLE_DIR, "pnpm_store"),
  pnpm_config_cache_dir: join(BUNDLE_DIR, "pnpm_cache"),
  pnpm_config_minimum_release_age: "0",
  pnpm_config_pm_on_fail: "ignore",
  MIX_ENV: "dev",
  CI: "false",
  ...extra,
});

const HOME_KEYS = ["HOME", "USERPROFILE", "HOMEDRIVE", "HOMEPATH"];

/** Programs that use the person's own settings (Go, Docker, Infisical) get their real home back */
const ownHome = () => Object.fromEntries(HOME_KEYS.map((key) => [key, process.env[key] || ""]));

const quote = (arg) => (/[\s"&|<>^]/.test(arg) ? `"${arg.replace(/"/g, '\\"')}"` : arg);

/** The log exists as soon as this returns, so it can be read right away */
const start = (command, args, { cwd, env, input = "", log = command, shell = isWindows } = {}) => {
  const file = join(LOGS_DIR, `${log}.log`),
    _created = writeFileSync(file, ""),
    out = createWriteStream(file, { flags: "a" }),
    line = shell ? [[command, ...args].map(quote).join(" "), []] : [command, args],
    child = spawn(...line, {
      cwd,
      env: runEnv(env),
      shell,
      stdio: [input ? "pipe" : "ignore", "pipe", "pipe"],
      detached: !isWindows,
    });
  child.stdin?.end(input);
  child.stdout.pipe(out, { end: false });
  child.stderr.pipe(out, { end: false });
  child.on("close", () => out.end());
  return { child, file, closed: new Promise((resolve) => out.on("finish", resolve)) };
};

const tail = (file, lines = 25) =>
  readFileSync(file, "utf8").trimEnd().split("\n").slice(-lines).join("\n");

const killGroup = (pid, signal = "SIGTERM") => {
  try {
    process.kill(-pid, signal);
  } catch {
    return null;
  }
};

/** Stops a program and everything it started */
const stop = ({ pid }) =>
  isWindows
    ? spawnSync("taskkill", ["/pid", String(pid), "/T", "/F"], { stdio: "ignore" })
    : killGroup(pid);

const hasExited = ({ exitCode, signalCode }) => exitCode !== null || signalCode !== null;

/**
 * Stops the app and waits until it is gone. On macOS and Linux a watcher then stops the project's
 * Vite within 2 seconds, so an app started any sooner would lose its own.
 */
const stopApp = async (child) => {
  const exited = new Promise((resolve) => child.once("exit", () => resolve(true)));
  if (hasExited(child)) return;
  stop(child);
  if (isWindows) return;
  if (!(await Promise.race([exited, sleep(10_000)]))) killGroup(child.pid, "SIGKILL");
  await sleep(4000);
};

/** Resolves with the log file and seconds taken; rejects with the end of the log on failure */
const run = async (command, args, { timeout = 20 * 60_000, ...options } = {}) => {
  const began = Date.now(),
    { child, file, closed } = start(command, args, options),
    timer = setTimeout(() => stop(child), timeout),
    code = await new Promise((resolve) => {
      child.on("error", ({ message }) => resolve(message));
      child.on("close", resolve);
    });
  clearTimeout(timer);
  if (code === 0) return { file, seconds: (Date.now() - began) / 1000 };
  await Promise.race([closed, new Promise((resolve) => setTimeout(resolve, 1000))]);
  throw new Error(`${[command, ...args].join(" ")} failed (${code})\n${tail(file)}`);
};

export { run, start, stop, stopApp, isWindows, ownHome, tail };
