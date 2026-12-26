#!/usr/bin/env node
/**
 * Deploys one generated project to local emulators of AWS, GCP and Azure, and checks it there. See
 * README.md. Results go to output/<cloud>.md and output/<cloud>.json.
 *
 * Usage: node run.mjs [aws] [gcp] [azure] [queue] [all] [--only staging|prod]
 *
 * @module test/cloud/run
 * @example
 * ```sh
 * node run.mjs aws
 * node run.mjs gcp --only staging
 * ```
 */
import { spawnSync } from "node:child_process";
import { join } from "node:path";
import { TEST_DIR, docker, isWindows, run } from "./lib/exec.mjs";
import { aws } from "./lib/clouds/aws.mjs";
import { azure } from "./lib/clouds/azure.mjs";
import { gcp } from "./lib/clouds/gcp.mjs";
import { cleanUp, deployChecks, saveSettings, variablesFor } from "./lib/deploy_checks.mjs";
import { projectFor, startInfisical } from "./lib/infisical.mjs";
import { queueStages, stopQueueDatabase } from "./lib/queue_checks.mjs";
import { runChecks, saveResults } from "./lib/results.mjs";
import { buildImages, makeSample, releaseFor } from "./lib/sample.mjs";
import { terraformIn } from "./lib/terraform.mjs";

const CLOUDS = { aws, gcp, azure };
const ENVS = ["staging", "prod"];

const args = process.argv.slice(2);
const [, ONLY] = args.join("\n").split("--only\n");
const NAMED = args.filter((arg) => !arg.startsWith("--") && arg !== ONLY);

const wanted = (name) => NAMED.includes("all") || NAMED.includes(name);

const inOrder = (items, action) =>
  items.reduce(async (earlier, item) => [...(await earlier), await action(item)], []);

const startEmulator = (name) => {
  const script = join(TEST_DIR, "install", name);
  return isWindows
    ? run(
        "powershell",
        ["-NoProfile", "-ExecutionPolicy", "Bypass", "-File", `${script}.ps1`, "start"],
        { log: "emulators" },
      )
    : run("sh", [`${script}.sh`, "start"], { log: "emulators" });
};

const terraformFor = async (context, folders) => {
  const { cloud, env, project } = context,
    more = await cloud.moreVariables?.();
  return terraformIn(folders[env], {
    override: cloud.override,
    certificate: cloud.certificate,
    variables: { ...variablesFor(context), ...more },
    env: {
      ...cloud.terraform?.env,
      INFISICAL_UNIVERSAL_AUTH_CLIENT_ID: project.clientId,
      INFISICAL_UNIVERSAL_AUTH_CLIENT_SECRET: project.clientSecret,
    },
    log: `terraform_${cloud.name}_${env}`,
  });
};

/** A stopped run leaves its deployment; the checks need an empty account */
const clearLeftovers = async ({ cloud, terraform }) =>
  (await terraform.resources()).length ? cleanUp({ cloud, terraform }) : null;

const checkEnv = async ({ cloud, project, folders }, env) => {
  const context = { cloud, env, project },
    _saved = await saveSettings(context),
    terraform = await terraformFor(context, folders),
    _cleared = await clearLeftovers({ cloud, terraform }),
    other = () => terraformFor({ ...context, env: "prod" }, folders),
    neighbour = env === "prod" ? null : other,
    checks = deployChecks({ ...context, terraform, neighbour });
  return runChecks(checks, { cloud: cloud.name, stage: env });
};

const checkCloud = async (infisical, cloud) => {
  console.log(`\n${cloud.title}`);
  await startEmulator(cloud.name);
  const folders = await releaseFor(cloud.name, cloud.queue),
    _images = await buildImages(cloud.name),
    project = await projectFor(infisical, cloud.name),
    stop = await cloud.prepare(),
    envs = ENVS.filter((env) => !ONLY || env === ONLY);
  try {
    const deployed = await inOrder(envs, (env) => checkEnv({ cloud, project, folders }, env)),
      results = deployed.flat();
    saveResults(cloud.name, results);
    return results;
  } finally {
    stop();
  }
};

const checkQueue = async () => {
  const stages = await queueStages(),
    results = (
      await inOrder(stages, ({ stage, checks }) => runChecks(checks, { cloud: "queue", stage }))
    ).flat();
  await stopQueueDatabase();
  saveResults("queue", results);
  return results;
};

const DATABASES = { postgres: "imm_cloud_postgres:17", cloud_sql: "imm_cloud_sql:17" };

const buildDatabases = () =>
  inOrder(Object.entries(DATABASES), ([target, image]) =>
    docker([
      ...["build", "--target", target, "-t", image],
      ...["-f", "images/postgres.dockerfile", "images"],
    ]),
  );

const main = async () => {
  if (!NAMED.length) throw new Error("Name what to test: aws, gcp, azure, queue or all");
  if (spawnSync("docker", ["info"], { stdio: "ignore" }).status !== 0)
    throw new Error("Docker is not running");
  await buildDatabases();
  await makeSample();
  const infisical = await startInfisical(),
    clouds = Object.values(CLOUDS).filter(({ name }) => wanted(name)),
    queue = wanted("queue") ? await checkQueue() : [],
    deployed = await inOrder(clouds, (cloud) => checkCloud(infisical, cloud)),
    failed = [...queue, ...deployed.flat()].filter(({ status }) => status !== "passed");
  console.log(`\n${failed.length} did not pass. Results: ${join(TEST_DIR, "output")}`);
  process.exitCode = failed.length ? 1 : 0;
};

main().catch(({ message }) => {
  console.error(message);
  process.exitCode = 2;
});
