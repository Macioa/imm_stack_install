/**
 * The imm_stack_install commands the local suite's Postgres sample is made with, in order.
 *
 * add_ui comes before the entities: a UI added later does not get the ones made before it.
 * add_payments comes before add_api, which is how a project that sells something grows; the
 * GraphQL server covers the web app and partner, so it sees the tagged and tenant schemas. The
 * Kafka queue comes last, so a machine without Docker can still start the app without it.
 *
 * @module test/lib/local/commands
 * @example
 * ```js
 * import { LOCAL_COMMANDS } from "./commands.mjs";
 * await runCommands(LOCAL_COMMANDS);
 * ```
 */
import { entityCommands } from "../commands.mjs";
import { ENTITIES } from "../entities.mjs";
import { APP, WORK_DIR } from "../paths.mjs";

const CLOUDS = ["gcp", "aws", "azure"];

/** Not every component: the file is named after them all, and Windows limits a path's length */
const RELEASED = "web,ui,db,auth,auth_db";

const LOCAL_COMMANDS = [
  { command: "init", args: [APP, "-cache", "-quick"], cwd: WORK_DIR },
  { command: "add_auth", args: ["-quick"] },
  { command: "add_ui", args: ["store", "-quick"] },
  ...ENTITIES.flatMap(entityCommands),
  { command: "add_payments", args: ["-quick"] },
  { command: "add_db", args: ["search", "-vector", "-quick"] },
  { command: "add_db", args: ["metrics", "-time_series", "-quick"] },
  { command: "add_api", args: ["partner", "-quick"] },
  { command: "add_graphql", args: ["web", "partner", "-quick"] },
  { command: "gen_channel", args: ["chat", "-quick"] },
  { command: "add_queue", args: ["jobs", "-quick"] },
  { command: "add_worker", args: ["announce", "-queue", "jobs", "-quick"] },
  { command: "add_queue", args: ["events", "-logstream", "-quick"] },
  { command: "add_worker", args: ["record_event", "-queue", "events", "-quick"] },
  { command: "add_mobile", args: ["-quick"] },
  ...CLOUDS.map((cloud) => ({ command: "release", args: ["live", RELEASED, "-cloud", cloud] })),
];

export { LOCAL_COMMANDS, CLOUDS };
