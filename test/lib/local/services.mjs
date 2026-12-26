/**
 * The servers the local suite needs: its own Postgres from the installed binaries, and Kafka and
 * TimescaleDB in Docker. Each gets a free port, and only what was started here is stopped.
 *
 * @module test/lib/local/services
 * @example
 * ```js
 * import { startPostgres, startContainers } from "./services.mjs";
 * const { port, stop } = await startPostgres();
 * const { kafkaPort, metricsPort, stop } = await startContainers();
 * ```
 */
import { spawnSync } from "node:child_process";
import { existsSync, globSync, rmSync } from "node:fs";
import { join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import { isWindows, ownHome, run } from "../exec.mjs";
import { LOGS_DIR, WORK_DIR } from "../paths.mjs";
import { freePort } from "../setup.mjs";

const DATA_DIR = join(WORK_DIR, "postgres");
const KAFKA_IMAGE = "apache/kafka:3.9.0";
const TIMESCALE_IMAGE = "timescale/timescaledb:latest-pg17";
const KAFKA = "imm_e2e_kafka";
/** Where Kafka answers what shares its network */
const KAFKA_INSIDE_PORT = 9094;
/** The log stream made by add_queue events */
const TOPIC = "events";
const TIMESCALE = "imm_e2e_timescale";

/** Where installers put Postgres; a newer version sorts last */
const POSTGRES_BINS = [
  "C:/Program Files/PostgreSQL/*/bin",
  "/opt/homebrew/opt/postgresql@*/bin",
  "/usr/local/opt/postgresql@*/bin",
  "/usr/lib/postgresql/*/bin",
];

const exe = (name) => (isWindows ? `${name}.exe` : name);

const postgresBin = () =>
  POSTGRES_BINS.flatMap((pattern) => globSync(pattern).sort())
    .filter((dir) => existsSync(join(dir, exe("initdb"))))
    .at(-1);

/** Quiet on purpose: on Windows the server would keep an inherited output open forever */
const pgCtl = (bin, args) =>
  spawnSync(join(bin, exe("pg_ctl")), ["-D", DATA_DIR, ...args], { stdio: "ignore" }).status;

const startServer = (bin, port) =>
  pgCtl(bin, [
    ...["-w", "-l", join(LOGS_DIR, "postgres.log"), "-o"],
    `-p ${port} -c listen_addresses=localhost -c max_connections=300`,
    "start",
  ]);

const startPostgres = async () => {
  const bin = postgresBin(),
    port = await freePort(5540);
  if (!bin) throw new Error("Postgres is not installed (version 14 or newer, with pgvector)");
  if (existsSync(DATA_DIR)) pgCtl(bin, ["-m", "immediate", "stop"]);
  rmSync(DATA_DIR, { recursive: true, force: true });
  await run(
    join(bin, exe("initdb")),
    ["-D", DATA_DIR, "-U", "postgres", "-A", "trust", "-E", "UTF8"],
    {
      shell: false,
      log: "postgres_init",
    },
  );
  if (startServer(bin, port) !== 0)
    throw new Error("Postgres did not start: see logs/postgres.log");
  return { port, stop: () => pgCtl(bin, ["-m", "immediate", "stop"]) };
};

const docker = (args, { log = "docker", ...options } = {}) =>
  run("docker", args, { shell: false, ...options, log, env: { ...ownHome(), ...options.env } });

const dockerRuns = () =>
  spawnSync("docker", ["info", "--format", "{{.ServerVersion}}"], { stdio: "ignore" }).status === 0;

const removeContainers = () =>
  spawnSync("docker", ["rm", "-f", "-v", KAFKA, TIMESCALE], { stdio: "ignore" });

const ready = (args) => spawnSync("docker", ["exec", ...args], { stdio: "ignore" }).status === 0;

const waitFor = async (what, isReady, tries = 90) => {
  if (isReady()) return true;
  if (!tries) throw new Error(`${what} did not start`);
  await sleep(1000);
  return waitFor(what, isReady, tries - 1);
};

/** The address Kafka tells its clients, one for tools inside its container, and a single node as both roles */
const kafkaSettings = (address) =>
  Object.entries({
    KAFKA_NODE_ID: 1,
    KAFKA_PROCESS_ROLES: "broker,controller",
    KAFKA_LISTENERS: "PLAINTEXT://:9092,INSIDE://:9094,CONTROLLER://:9093",
    KAFKA_ADVERTISED_LISTENERS: `PLAINTEXT://${address},INSIDE://localhost:9094`,
    KAFKA_CONTROLLER_LISTENER_NAMES: "CONTROLLER",
    KAFKA_LISTENER_SECURITY_PROTOCOL_MAP:
      "CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT,INSIDE:PLAINTEXT",
    KAFKA_CONTROLLER_QUORUM_VOTERS: "1@localhost:9093",
    KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR: 1,
    KAFKA_GROUP_INITIAL_REBALANCE_DELAY_MS: 0,
  });

const kafkaArgs = (port) => [
  ...["run", "-d", "--name", KAFKA, "-p", `127.0.0.1:${port}:9092`],
  ...kafkaSettings(`localhost:${port}`).flatMap(([key, value]) => ["-e", `${key}=${value}`]),
  KAFKA_IMAGE,
];

const timescaleArgs = (port) => [
  ...["run", "-d", "--name", TIMESCALE, "-p", `127.0.0.1:${port}:5432`],
  ...["-e", "POSTGRES_PASSWORD=postgres", TIMESCALE_IMAGE],
];

/** Over TCP: the image first runs a private server to set itself up */
const TIMESCALE_READY = [TIMESCALE, "pg_isready", "-h", "127.0.0.1", "-U", "postgres"];

const kafkaStarted = () => {
  const { stdout } = spawnSync("docker", ["logs", KAFKA], { encoding: "utf8" });
  return /Kafka Server started/.test(stdout);
};

/**
 * Works around a first start of the sample failing: it creates its topic and asks for positions
 * before Kafka has a leader for it or a group coordinator. Reading the topic first makes both.
 */
const warmUpKafka = () =>
  spawnSync(
    "docker",
    [
      ...["exec", KAFKA, "/opt/kafka/bin/kafka-console-consumer.sh"],
      ...["--bootstrap-server", "localhost:9094", "--topic", TOPIC, "--group", "warm_up"],
      ...["--timeout-ms", "10000"],
    ],
    { stdio: "ignore" },
  );

const startContainers = async () => {
  if (!dockerRuns()) return { docker: false, stop: () => null };
  const kafkaPort = await freePort(9192),
    metricsPort = await freePort(5640);
  removeContainers();
  await docker(kafkaArgs(kafkaPort), { log: "docker_kafka" });
  await docker(timescaleArgs(metricsPort), { log: "docker_timescale" });
  await waitFor("Kafka", kafkaStarted);
  warmUpKafka();
  await waitFor("TimescaleDB", () => ready(TIMESCALE_READY));
  return { docker: true, kafkaPort, metricsPort, stop: removeContainers };
};

export { startPostgres, startContainers, docker, KAFKA, KAFKA_INSIDE_PORT };
