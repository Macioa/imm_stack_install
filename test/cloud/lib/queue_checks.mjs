/**
 * Moves one queue from the app's server to a stand-alone runner, then to the database, by changing
 * its line of config alone. The clouds' own queues are the next step, checked by deploy_checks.mjs.
 * A log stream is a type of its own, so Kafka is checked beside them, not as a step.
 *
 * Every stage is the same project in its server image, against one database that stays.
 *
 * @module test/cloud/lib/queue_checks
 * @example
 * ```js
 * import { queueStages } from "./queue_checks.mjs";
 * const stages = await queueStages();
 * ```
 */
import { askInside, logsOf } from "./containers.mjs";
import { attempt, docker, run, waitFor } from "./exec.mjs";
import { buildServer, copySample, setQueue } from "./sample.mjs";

const NETWORK = "imm_cloud_queue";
const DATABASE = "imm_cloud_queue_db";
const APP = "imm_cloud_queue_app";
const RUNNER = "imm_cloud_queue_runner";
const PASSWORD = "cloud-test-password";
const MIGRATE = "mix ecto.migrate --no-compile";
const SERVE = "mix phx.server --no-compile --no-deps-check";

const STAGES = [
  { stage: "on the server", folder: "queue_server", options: "" },
  {
    stage: "stand-alone",
    folder: "queue_standalone",
    options: 'run_on: :dedicated_phoenix, options: [query: {"runner", "runner.internal"}]',
    runner: true,
  },
  { stage: "in the database", folder: "queue_database", options: "handler: :oban" },
];

const SETTINGS = {
  APP_ENV: "staging",
  PHX_SERVER: "true",
  SECRET_KEY_BASE: "cloud-test-only-".repeat(5),
  CLOUD_DATABASE_HOST: DATABASE,
  CLOUD_DATABASE_NAME: "cloud_db",
  CLOUD_DATABASE_USER: "postgres",
  CLOUD_DATABASE_PASSWORD: PASSWORD,
  CLOUD_DATABASE_SSL: "false",
};

const envArgs = (env) => Object.entries(env).flatMap(([name, value]) => ["-e", `${name}=${value}`]);

/** Started with --rm, so stopping one is all the cleaning up it needs */
const stopContainer = (name) => attempt(() => docker(["stop", "-t", "5", name]));

const startDatabase = async () => {
  await attempt(() => docker(["network", "create", NETWORK]));
  await stopContainer(DATABASE);
  await docker([
    ...["run", "-d", "--rm", "--name", DATABASE, "--network", NETWORK],
    ...envArgs({ POSTGRES_PASSWORD: PASSWORD, POSTGRES_DB: "cloud_db" }),
    "imm_cloud_postgres:17",
  ]);
  return waitFor("the database", () =>
    docker(["exec", DATABASE, "pg_isready", "-h", "127.0.0.1", "-U", "postgres"]),
  );
};

/** Both servers join one Erlang cluster by address; the queue tells them apart by node name */
const serverCommand = (node, migrate) => {
  const prepare = migrate ? `${MIGRATE} && ` : "",
    [mix, ...rest] = SERVE.split(" ");
  return `${prepare}elixir --name ${node}@$(hostname -i) --cookie cloud -S ${mix} ${rest.join(" ")}`;
};

const startServer = async ({ folder }, { name, node, alias, migrate }) => {
  await stopContainer(name);
  return docker([
    ...["run", "-d", "--rm", "--name", name, "--network", NETWORK, "--network-alias", alias],
    ...envArgs(SETTINGS),
    ...[`imm_cloud_${folder}:latest`, "sh", "-c", serverCommand(node, migrate)],
  ]);
};

const answers = async () => (await askInside(APP, 4000, "/nodes")).status === 200;

const startStage = async (stage) => {
  await startServer(stage, { name: APP, node: "main", alias: "main.internal", migrate: true });
  await waitFor("the server", answers, 120);
  if (!stage.runner) return "one server";
  await startServer(stage, { name: RUNNER, node: "runner", alias: "runner.internal" });
  await waitFor("the runner to join", async () => (await clusterSize()) > 1, 90);
  return "a server and its runner";
};

const clusterSize = async () => {
  const { body } = await askInside(APP, 4000, "/nodes"),
    { connected_nodes = [] } = body;
  return connected_nodes.length + 1;
};

const note = async (title) => {
  const { body } = await askInside(APP, 4000, "/api/note");
  return (body.data || []).find(({ example2 }) => example2 === title);
};

const sendMessage = async (title) => {
  const { status, body } = await askInside(APP, 4000, "/api/cloud_test", {
    method: "POST",
    json: { title },
  });
  if (status !== 202) throw new Error(`Sending answered ${status}: ${JSON.stringify(body)}`);
};

const changedFiles = async (dir) =>
  (await run("git", ["diff", "--name-only", "HEAD"], { cwd: dir, log: "git" })).split("\n");

const configCheck = ({ dir, options }) => ({
  name: "Only the queue's line of config changes",
  required: true,
  run: async () => {
    setQueue(dir, options);
    const changed = (await changedFiles(dir)).filter(Boolean),
      other = changed.filter((file) => file !== "config/config.exs");
    if (other.length) throw new Error(`Also changed: ${other.join(", ")}`);
    return options || "the default";
  },
});

const buildCheck = ({ folder }) => ({
  name: "The server image builds with the queue's packages",
  required: true,
  run: async () => {
    await buildServer(folder);
    return "built";
  },
});

const startCheck = (stage) => ({
  name: "The app starts",
  required: true,
  run: () => startStage(stage),
});

const deliveryCheck = ({ runner }) => ({
  name: "A message reaches the same worker",
  run: async () => {
    const title = `queued ${Date.now()}`;
    await sendMessage(title);
    await waitFor("the worker's note", () => note(title), 60);
    if (!runner) return "saved by the worker";
    if (!(await logsOf(RUNNER)).includes(title)) throw new Error("It ran on the main server");
    return "saved by the worker on the runner, not on the server";
  },
});

const stopCheck = () => ({
  name: "The app stops",
  always: true,
  run: async () => {
    await stopContainer(RUNNER);
    await stopContainer(APP);
    return "stopped";
  },
});

const checksFor = async (stage) => {
  const { dir } = await copySample(stage.folder),
    full = { ...stage, dir };
  return {
    stage: stage.stage,
    checks: [configCheck, buildCheck, startCheck, deliveryCheck, stopCheck].map((check) =>
      check(full),
    ),
  };
};

const queueStages = async () => {
  await startDatabase();
  return Promise.all(STAGES.map(checksFor));
};

const stopQueueDatabase = () => stopContainer(DATABASE);

export { queueStages, stopQueueDatabase };
