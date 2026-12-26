/**
 * Runs the Terraform that imm_stack_install -release wrote, unedited. The emulator's addresses go in an
 * override file beside it, which Terraform merges over the provider block.
 *
 * It runs in a container: the version is always the same, the emulators and Infisical have the one
 * address the deployed apps use, and Azure's provider can trust the emulator's certificate
 * (SSL_CERT_DIR) without adding it to this computer.
 *
 * @module test/cloud/lib/terraform
 * @example
 * ```js
 * import { terraformIn } from "./terraform.mjs";
 * const terraform = await terraformIn(dir, { override, variables: { image_tag: "latest" } });
 * await terraform.apply();
 * ```
 */
import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { attempt, docker } from "./exec.mjs";

const IMAGE = "hashicorp/terraform:1.14";
const APPLY_TIME = 15 * 60_000;
/** A proxy that is not there: a provider call the override misses fails instead of leaving */
const NO_WAY_OUT = {
  HTTP_PROXY: "http://127.0.0.1:9",
  HTTPS_PROXY: "http://127.0.0.1:9",
  NO_PROXY: "host.docker.internal",
};

/** No changes, or the names of what would change, from terraform plan's JSON lines */
const plannedChanges = (output) =>
  output
    .split("\n")
    .filter((line) => line.startsWith("{"))
    .map((line) => JSON.parse(line))
    .filter(({ type }) => type === "planned_change")
    .map(({ change }) => `${change.action} ${change.resource.addr}`);

/** One resource's attributes, by its address, in what terraform show -json calls values */
const resourceIn = ({ root_module }, address) => {
  const found = root_module.resources.find((resource) => resource.address === address);
  if (!found) throw new Error(`Terraform has no ${address}`);
  return found.values;
};

const PLAN = "emulator.tfplan";

const inContainer = (dir, env, log) => (args) =>
  docker(
    [
      ...["run", "--rm", "-v", `${dir}:/release`, "-w", "/release"],
      ...["--add-host", "host.docker.internal:host-gateway"],
      ...Object.keys(env).flatMap((name) => ["-e", name]),
      ...[IMAGE, ...args],
    ],
    { log, env, timeout: APPLY_TIME },
  );

const terraformIn = async (
  dir,
  { override, certificate, variables = {}, env = {}, log = "terraform" },
) => {
  const values = Object.entries(variables).map(([name, value]) => [`TF_VAR_${name}`, value]),
    allEnv = { ...env, ...Object.fromEntries(values) },
    download = inContainer(dir, allEnv, log),
    terraform = inContainer(dir, { ...allEnv, ...NO_WAY_OUT }, log),
    common = ["-input=false", "-no-color"],
    targets = (names) => names.map((name) => `-target=${name}`);
  writeFileSync(join(dir, "emulator_override.tf"), override);
  if (certificate)
    writeFileSync(join(dir, "emulator.crt"), await (await fetch(certificate)).text());
  await download(["init", ...common]);
  return {
    apply: (only = []) => terraform(["apply", "-auto-approve", ...common, ...targets(only)]),
    destroy: () => terraform(["destroy", "-auto-approve", ...common]),
    forget: (...addresses) => terraform(["state", "rm", ...addresses]),
    changes: async () => plannedChanges(await terraform(["plan", "-json", "-input=false"])),
    /** An empty folder has no state to list, which Terraform calls an error */
    resources: async () =>
      ((await attempt(() => terraform(["state", "list"]))) || "").split("\n").filter(Boolean),
    show: async (address) => {
      const { values: state } = JSON.parse(await terraform(["show", "-json"]));
      return resourceIn(state, address);
    },
    /** The same for what Terraform would deploy, whether or not the cloud accepted it yet */
    planned: async (address) => {
      const _plan = await terraform(["plan", `-out=${PLAN}`, ...common]),
        { planned_values } = JSON.parse(await terraform(["show", "-json", PLAN]));
      return resourceIn(planned_values, address);
    },
  };
};

export { terraformIn };
