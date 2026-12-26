/**
 * The one project every cloud is tested with, made by this checkout's imm_stack_install: a web API,
 * an added API, a GraphQL server, a database, a queue and its worker, released with -public. A copy
 * per cloud differs only in its queue's handler and in the release files written for that cloud.
 *
 * The edits are a developer's: an endpoint that puts a message on the queue, and a worker that saves
 * a note, so a delivered message can be seen through the API. Emulator addresses are read from
 * Infisical, like any other setting.
 *
 * @module test/cloud/lib/sample
 * @example
 * ```js
 * import { makeSample, releaseFor, buildImages } from "./sample.mjs";
 * await makeSample();
 * const { staging } = await releaseFor("aws", { handler: "sqs", processOn: "lambda" });
 * await buildImages("aws");
 * ```
 */
import { cpSync, existsSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { databaseAuthority } from "./containers.mjs";
import { REPO_DIR, WORK_DIR, docker, isWindows, run } from "./exec.mjs";

const APP = "cloud";
const TOOL = join(WORK_DIR, "tool", isWindows ? "imm_stack_install.exe" : "imm_stack_install");
/** The bundle the other suites install too; the local suite names it when it runs this one */
const TOOL_HOME = process.env.IMM_STACK_HOME || join(REPO_DIR, "test", ".work", "bundle");
/** Named by the caller to get samples of its own code; without a name they are kept and used again */
const SAMPLES = process.env.CLOUD_SAMPLES || "";
const SAMPLES_DIR = join(WORK_DIR, SAMPLES);
const BASE_DIR = join(SAMPLES_DIR, `${APP}_umbrella`);
/** What anyone may call, and the port of each */
const APIS = { web: 4000, partner: 4003, graphql: 4004 };
const COMPONENTS = [...Object.keys(APIS), "db", "jobs_queue", "announce_worker"];
/** Components with a program to run: the db component is the cloud's own server */
const IMAGES = COMPONENTS.filter((name) => name !== "db");

const runTool = (command, args, cwd = BASE_DIR, options = {}) =>
  run(TOOL, [`-${command}`, ...args], {
    cwd,
    log: "imm_stack_install",
    ...options,
    env: { IMM_STACK_HOME: TOOL_HOME, ...options.env },
  });

const git = (cwd, args) =>
  run("git", ["-c", "user.name=cloud", "-c", "user.email=cloud@localhost", ...args], {
    cwd,
    log: "git",
  });

const commit = async (cwd, message) => {
  await git(cwd, ["add", "-A"]);
  return git(cwd, ["commit", "--quiet", "--allow-empty", "-m", message]);
};

/** Fails when the generated code no longer holds the text, instead of testing an unedited sample */
const swap = (text, from, to) => {
  if (!text.includes(from)) throw new Error(`The sample has no: ${from}`);
  return text.replace(from, () => to);
};

const edit = (file, change) => writeFileSync(file, change(readFileSync(file, "utf8")));

const CONTROLLER = `defmodule CloudWeb.CloudTestController do
  @moduledoc "The cloud test's button: puts one message on the jobs queue."
  use CloudWeb, :controller

  def create(conn, %{"title" => _title} = payload) do
    case ImmQueue.send("jobs", %{payload: payload}) do
      {:ok, id} -> conn |> put_status(:accepted) |> json(%{sent: id})
      {:error, reason} -> conn |> put_status(:bad_gateway) |> json(%{error: inspect(reason)})
    end
  end
end
`;

const NOTE_ROUTES = '    resources "/note", NoteController';

const WORK = `  def perform(%ImmQueue.Message{payload: payload}) do
    Logger.info("CloudAnnounceWorker: #{inspect(payload)}")
    :ok
  end`;

const SAVE_NOTE = `  def perform(%ImmQueue.Message{payload: %{"fail" => true} = payload}) do
    Logger.info("CloudAnnounceWorker fails: #{inspect(payload)}")
    {:error, "asked to fail"}
  end

  def perform(%ImmQueue.Message{payload: payload}) do
    Logger.info("CloudAnnounceWorker: #{inspect(payload)}")

    Cloud.NoteContext.create_note(%{
      "example1" => 1,
      "example2" => payload["title"],
      "example3" => 1.0
    })
  end`;

const EMULATORS = `
# The cloud test's emulators, instead of the real clouds
if endpoint = Cloud.Settings.get("CLOUD_TEST_SQS") do
  config :imm_queue,
    sqs: [
      endpoint: endpoint,
      config: [region: "us-east-1", access_key_id: "test", secret_access_key: "test"]
    ]
end

if base_url = Cloud.Settings.get("CLOUD_TEST_PUBSUB") do
  config :imm_queue,
    google_pubsub: [
      base_url: base_url,
      token_generator: {List, :to_tuple, [[:ok, "test"]]}
    ]
end

# Terraform's own connection string, at the emulator's address and without its certificate
if host = Cloud.Settings.get("CLOUD_TEST_SERVICE_BUS") do
  connection = Cloud.Settings.get("SERVICE_BUS_CONNECTION_STRING")
  true = connection =~ "Endpoint="

  config :imm_queue,
    service_bus: [
      connection_string:
        String.replace(connection, ~r/Endpoint=[^;]*/, "Endpoint=amqp://#{host}:5673") <>
          ";UseDevelopmentEmulator=true",
      management_url: "http://#{host}:4577/devstoreaccount1-servicebus"
    ]

  # Azure sets it in every container app, the emulator in none
  System.put_env("CONTAINER_APP_NAME", "emulated")
end
`;

const addTestCode = (dir) => {
  const app = (...parts) => join(dir, "apps", ...parts);
  writeFileSync(
    app("cloud_web", "lib", "cloud_web", "controllers", "cloud_test_controller.ex"),
    CONTROLLER,
  );
  edit(app("cloud_web", "lib", "cloud_web", "router.ex"), (text) =>
    swap(
      text,
      NOTE_ROUTES,
      `    post("/cloud_test", CloudTestController, :create)\n${NOTE_ROUTES}`,
    ),
  );
  edit(app("cloud_announce_worker", "lib", "cloud_announce_worker.ex"), (text) =>
    swap(text, WORK, SAVE_NOTE),
  );
  edit(join(dir, "config", "runtime.exs"), (text) => text + EMULATORS);
};

/** -install also sets up the coding agents it finds; a home of its own keeps it out of the person's */
const HOME_DIR = join(WORK_DIR, "home");
const INSTALL_ENV = {
  HOME: HOME_DIR,
  USERPROFILE: HOME_DIR,
  CLAUDE_CONFIG_DIR: join(HOME_DIR, ".claude"),
  IMM_STACK_NO_BROWSER: "1",
};

const buildTool = async () => {
  if (SAMPLES || !existsSync(TOOL))
    await run("go", ["build", "-o", TOOL, "."], { cwd: REPO_DIR, log: "tool" });
  mkdirSync(HOME_DIR, { recursive: true });
  if (!existsSync(join(TOOL_HOME, "bundle.json")))
    await runTool("install", [], WORK_DIR, { env: INSTALL_ENV, timeout: 60 * 60_000 });
  return runTool("settings", ["gitDom:", "false"], WORK_DIR);
};

const COMMANDS = [
  ["genfile", ["note", "-quick"]],
  ["gen", [".genfile_note.ts", "-quick"]],
  ["add_api", ["partner", String(APIS.partner), "-quick"]],
  ["add_graphql", ["web", String(APIS.graphql), "-quick"]],
  ["add_queue", ["jobs", "-quick"]],
  ["add_worker", ["announce", "-queue", "jobs", "-quick"]],
];

/** Made once: delete .work to start over */
const makeSample = async () => {
  if (existsSync(BASE_DIR)) return "already made";
  mkdirSync(SAMPLES_DIR, { recursive: true });
  await buildTool();
  await runTool("init", [APP, "-cache", "-quick"], SAMPLES_DIR);
  await git(BASE_DIR, ["init", "--quiet"]);
  await commit(BASE_DIR, "init");
  await COMMANDS.reduce(async (earlier, [command, args]) => {
    await earlier;
    await runTool(command, args);
    return commit(BASE_DIR, `${command} ${args.join(" ")}`);
  }, Promise.resolve());
  addTestCode(BASE_DIR);
  await commit(BASE_DIR, "cloud test code");
  return "made";
};

const ENTRY = /\[id: "jobs", type: :queue,.*? workers:/;

/** The queue's migration: only this line of config changes, never a worker or a publisher */
const setQueue = (dir, options = "") =>
  edit(join(dir, "config", "config.exs"), (text) =>
    text.replace(ENTRY, () => `[id: "jobs", type: :queue,${options && ` ${options},`} workers:`),
  );

const copySample = async (name) => {
  const dir = join(SAMPLES_DIR, name);
  if (existsSync(dir)) return { dir, made: false };
  await git(SAMPLES_DIR, ["clone", "--quiet", BASE_DIR, dir]);
  return { dir, made: true };
};

const releaseDir = (dir, env) => join(dir, "docker", "build", env);

const writeReleases = async (cloud, dir, { handler, processOn }) => {
  const released = [COMPONENTS.join(","), "-cloud", cloud, "-public"];
  if (handler) setQueue(dir, `handler: :${handler}`);
  if (processOn)
    await runTool(
      "add_worker",
      ["announce", "-process_on", processOn, "-env", "prod", "-quick"],
      dir,
    );
  await runTool("release", ["staging", ...released], dir);
  await runTool("release", ["prod", ...released], dir);
  await commit(dir, `release for ${cloud}`);
};

/** Terraform gets a folder of its own outside the project, so its state is never in the sample */
const copyTerraform = (cloud, dir, env) => {
  const from = releaseDir(dir, env),
    source = readdirSync(from).find((name) => name.endsWith(`__${cloud}`)),
    to = join(WORK_DIR, "terraform", cloud, env);
  cpSync(join(from, source), to, { recursive: true });
  return to;
};

const releaseFor = async (cloud, queue) => {
  const { dir, made } = await copySample(cloud);
  if (made) await writeReleases(cloud, dir, queue);
  return {
    staging: copyTerraform(cloud, dir, "staging"),
    prod: copyTerraform(cloud, dir, "prod"),
  };
};

const imageName = (cloud, component) => `imm_cloud_${cloud}_${component}:latest`;

/** New for each run, so the registry never holds the images before the test pushes them */
const IMAGE_TAG = `run-${Date.now().toString(36)}`;

const findDockerfile = (folder) => {
  const files = releaseDir(join(SAMPLES_DIR, folder), "staging"),
    name = readdirSync(files).find((file) => file.endsWith(".dockerfile"));
  return name && join(files, name);
};

const buildTarget = (folder, target, image) => {
  return docker(["build", "-f", findDockerfile(folder), "--target", target, "-t", image, "."], {
    cwd: join(SAMPLES_DIR, folder),
    log: `build_${folder}`,
    timeout: 30 * 60_000,
  });
};

/** One after another: each build already uses every core, and shares its layers with the next */
const buildImages = (cloud) =>
  IMAGES.reduce(async (earlier, target) => {
    await earlier;
    return buildTarget(cloud, target, imageName(cloud, target));
  }, Promise.resolve());

/** The images as deployed: the emulator's databases are signed by an authority made on the spot */
const trustedName = (cloud, component) => `imm_cloud_${cloud}_${component}:trusted`;

const trustScript = (file) => (file ? `printf '%s\\n' "$AUTHORITY" >> ${file}` : "true");

/** Adds the database's authority to the image's own list, where the real cloud's already is */
const trustDatabase = async ({ name, authorities }, { address, host, port }) => {
  const authority = await databaseAuthority(address || host, port);
  return Promise.all(
    IMAGES.map((component) =>
      docker(["build", "--build-arg", "AUTHORITY", "-t", trustedName(name, component), "-"], {
        env: { AUTHORITY: authority },
        input: [
          `FROM ${imageName(name, component)}`,
          "ARG AUTHORITY",
          "USER root",
          `RUN ${trustScript(authorities)}`,
          "USER app",
        ].join("\n"),
        log: `trust_${name}`,
      }),
    ),
  );
};

/** The whole project as one server */
const buildServer = async (folder) => {
  if (!findDockerfile(folder))
    await runTool("release", ["staging", COMPONENTS.join(",")], join(SAMPLES_DIR, folder));
  return buildTarget(folder, "elixir_server", `imm_cloud_${folder}:latest`);
};

export {
  APIS,
  IMAGE_TAG,
  IMAGES,
  makeSample,
  copySample,
  setQueue,
  releaseFor,
  buildImages,
  buildServer,
  trustedName,
  trustDatabase,
};
