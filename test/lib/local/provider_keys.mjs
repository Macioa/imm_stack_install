/**
 * The sign-in and payment keys in Infisical cloud, read with the login the Infisical CLI already has
 * on this computer. Without a login there are none, and the checks that need them are warnings.
 *
 * The values are returned to the caller only: never printed, logged or written to a file.
 *
 * @module test/lib/local/provider_keys
 * @example
 * ```js
 * import { readProviderKeys } from "./provider_keys.mjs";
 * const { STRIPE_SECRET_KEY } = readProviderKeys();
 * ```
 */
import { spawnSync } from "node:child_process";
import { existsSync } from "node:fs";
import { join } from "node:path";
import { isWindows } from "../exec.mjs";
import { PROVIDERS } from "../oauth.mjs";

/** The project that holds the test keys */
const PROJECT = process.env.E2E_INFISICAL_PROJECT || "infpid";
const ENVIRONMENT = "dev";

const SIGN_IN = Object.keys(PROVIDERS).join("|").toUpperCase();
/** Email settings stay behind, so no real email is sent */
const WANTED = new RegExp(`^((${SIGN_IN})_CLIENT_(ID|SECRET)|(STRIPE|PAYPAL)_\\w+)$`);

/** npm's Windows launcher is a batch file around the real program */
const program = () => {
  const real = join(process.env.APPDATA || "", "npm/node_modules/@infisical/cli/bin/infisical.exe");
  return isWindows && existsSync(real) ? real : "infisical";
};

/** What the CLI answers, or an empty list without the CLI or a login */
const ask = (args) => {
  const { status, stdout } = spawnSync(
    program(),
    [...args, "-o", "json", "--silent", "--telemetry=false"],
    { encoding: "utf8", stdio: ["ignore", "pipe", "ignore"], timeout: 60_000 },
  );
  return status === 0 ? JSON.parse(stdout) || [] : [];
};

const readProviderKeys = () => {
  const projects = ask(["secrets-manager", "projects", "get"]),
    { id } = projects.find(({ name }) => name === PROJECT) || {},
    secrets = id ? ask(["secrets", "--projectId", id, "--env", ENVIRONMENT, "--recursive"]) : [];
  return Object.fromEntries(
    secrets
      .filter(({ secretKey, secretValue }) => secretValue && WANTED.test(secretKey))
      .map(({ secretKey, secretValue }) => [secretKey, secretValue]),
  );
};

export { readProviderKeys };
