/**
 * A Postgres of the run's own, from the installed binaries, on a free port. Its data folder is new
 * every time, and only the server started here is stopped.
 *
 * @module test/lib/postgres
 * @example
 * ```js
 * import { startPostgres } from "./postgres.mjs";
 * const { port, stop } = await startPostgres();
 * ```
 */
import { spawnSync } from "node:child_process";
import { existsSync, globSync, rmSync } from "node:fs";
import { join } from "node:path";
import { isWindows, run } from "./exec.mjs";
import { LOGS_DIR, WORK_DIR } from "./paths.mjs";
import { freePort } from "./setup.mjs";

const DATA_DIR = join(WORK_DIR, "postgres");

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

/** Linux packages put the socket in a folder only their own user can write; the port is enough */
const NO_SOCKET = isWindows ? "" : " -c unix_socket_directories=''";

const startServer = (bin, port) =>
  pgCtl(bin, [
    ...["-w", "-l", join(LOGS_DIR, "postgres.log"), "-o"],
    `-p ${port} -c listen_addresses=localhost -c max_connections=300${NO_SOCKET}`,
    "start",
  ]);

const startPostgres = async () => {
  const bin = postgresBin(),
    port = await freePort(5540);
  if (!bin) throw new Error("Postgres is not installed (version 14 or newer; the local suite also needs pgvector)");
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

export { startPostgres };
