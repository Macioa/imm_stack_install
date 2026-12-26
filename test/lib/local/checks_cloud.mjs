/**
 * Deploys a release to each cloud's emulator, by running the cloud tests (test/cloud) as the program
 * they are. One check here stands for all of a cloud's checks, in staging and prod.
 *
 * @module test/lib/local/checks_cloud
 * @example
 * ```js
 * import { cloudCheck } from "./checks_cloud.mjs";
 * const checks = ["gcp", "aws", "azure"].map(cloudCheck);
 * ```
 */
import { existsSync, readFileSync, rmSync } from "node:fs";
import { join } from "node:path";
import { run } from "../exec.mjs";
import { TEST_DIR } from "../paths.mjs";
import { needsDocker } from "./checks_app.mjs";
import { evidence } from "./evidence.mjs";

const CLOUD_DIR = join(TEST_DIR, "cloud");
const DEPLOY_TIME = 90 * 60_000;

/** The cloud tests use this computer's own tools and home, not the bundle's */
const OWN_ENV = {
  HEX_HOME: undefined,
  MIX_HOME: undefined,
  MIX_ENV: undefined,
  CI: undefined,
  ...process.env,
};

const resultsFile = (cloud) => join(CLOUD_DIR, "output", `${cloud}.json`);

/** Named by commit, so what is deployed was made by the code being tested */
const samplesOf = (commit) => (commit ? commit.slice(0, 7) : `edited_${Date.now().toString(36)}`);

const deploy = async (cloud, commit) => {
  const file = resultsFile(cloud),
    _earlier = rmSync(file, { force: true }),
    problem = await run(process.execPath, ["run.mjs", cloud], {
      cwd: CLOUD_DIR,
      env: { ...OWN_ENV, CLOUD_SAMPLES: samplesOf(commit) },
      log: `cloud_${cloud}`,
      shell: false,
      timeout: DEPLOY_TIME,
    }).catch((error) => error);
  if (!existsSync(file)) throw problem;
  return JSON.parse(readFileSync(file, "utf8"));
};

const failures = (results) =>
  results
    .filter(({ status }) => status !== "passed")
    .map(({ stage, name }) => `${stage}: ${name}`)
    .join("; ");

const cloudCheck = (cloud) => ({
  area: "Clouds, on emulators",
  name: `${cloud}: a release is deployed, serves every API and runs its queue`,
  blank: true,
  needs: needsDocker,
  run: async ({ page, commit }) => {
    const results = await deploy(cloud, commit),
      failed = failures(results);
    if (failed) throw new Error(`${failed} (logs/cloud_${cloud}.log)`);
    await evidence(
      page,
      `${cloud}, on its emulator`,
      results.map(({ stage, name, detail }) => [`${stage}: ${name}`, detail.split("\n")[0]]),
    );
  },
});

export { cloudCheck };
