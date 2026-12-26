/**
 * What is checked of one deployment: Terraform, hosting, the database, Infisical and the cloud
 * queue. The same list runs on every cloud and in both envs: staging reads env vars and Infisical,
 * prod reads Infisical alone.
 *
 * @module test/cloud/lib/deploy_checks
 * @example
 * ```js
 * import { deployChecks } from "./deploy_checks.mjs";
 * await runChecks(deployChecks({ cloud, env: "staging", terraform, project }), record);
 * ```
 */
import { randomBytes } from "node:crypto";
import { attempt, waitFor } from "./exec.mjs";
import { askInside, findContainer, logsOf, runImage } from "./containers.mjs";
import { APIS, IMAGE_TAG, trustDatabase, trustedName } from "./sample.mjs";

const PASSWORD = "cloud-test-password";

const CONNECT =
  "Application.ensure_all_started(:ssl); " +
  '{:ok, _, _} = Ecto.Migrator.with_repo(Cloud.Repo, &(&1.query!("select 1")))';

const MIGRATE =
  "Application.ensure_all_started(:ssl); " +
  "{:ok, _, _} = Ecto.Migrator.with_repo(Cloud.Repo, &Ecto.Migrator.run(&1, :up, all: true))";

/** What Terraform passes the web container: its settings, or in prod its Infisical login alone */
const containerEnv = async ({ cloud, terraform }) => {
  const env = cloud.webEnv(await terraform.planned(cloud.webResource));
  return Object.fromEntries(env.map(({ name, value }) => [name, value]));
};

const runWeb = async (context, settings, code, log) => {
  const { cloud, env, terraform } = context,
    { host, address } = await cloud.database(terraform);
  return runImage(trustedName(cloud.name, "web"), settings, ["bin/web", "eval", code], {
    log: `${log}_${cloud.name}_${env}`,
    hosts: address ? { [host]: address } : {},
  });
};

const evaluate = async (context, code, log) =>
  runWeb(context, await containerEnv(context), code, log);

const variablesFor = ({ project, env, cloud }) => ({
  db_password: PASSWORD,
  image_tag: IMAGE_TAG,
  infisical_project_id: project.id,
  infisical_env: env,
  infisical_host: project.site,
  infisical_client_id: project.clientId,
  infisical_client_secret: project.clientSecret,
  ...cloud.variables,
});

/** Only prod needs a secret key from its owner: Terraform makes one elsewhere */
const saveSettings = ({ cloud, project, env }) =>
  project.save(env, {
    ...(env === "prod" ? { SECRET_KEY_BASE: randomBytes(48).toString("base64url") } : {}),
    ...cloud.settings,
  });

/** Asks a deployed API's container, from its own network */
const askApi = async (cloud, name, path, options) =>
  askInside(await findContainer(cloud.containerOf(name)), APIS[name], path, options);

const askWeb = (cloud, path, options) => askApi(cloud, "web", path, options);

const forEachApi = (action) => Promise.all(Object.keys(APIS).map(action));

/** The notes whose title is given, through the deployed API */
const notesTitled = async ({ cloud }, title) => {
  const { body } = await askWeb(cloud, "/api/note");
  return (body.data || []).filter(({ example2 }) => example2 === title);
};

const send = async ({ cloud }, payload) => {
  const { status, body } = await askWeb(cloud, "/api/cloud_test", {
    method: "POST",
    json: payload,
  });
  if (status !== 202) throw new Error(`Sending answered ${status}: ${JSON.stringify(body)}`);
  return body;
};

const quote = (value) => JSON.stringify(value).slice(0, 200);

const applyCheck = (context) => ({
  name: "Terraform applies to an empty account in one go",
  run: async () => {
    await context.terraform.apply();
    return `${(await context.terraform.resources()).length} resources`;
  },
});

const publishCheck = (context) => ({
  name: "Applying again with the images pushed completes the deployment",
  run: async () => {
    const { cloud, terraform } = context;
    await terraform.apply(cloud.firstTargets);
    await trustDatabase(cloud, await cloud.database(terraform));
    await cloud.publishImages(terraform);
    await terraform.apply();
    return "complete";
  },
});

/** Past a failed apply, by removing by hand what blocks the next one */
const deployedCheck = (context) => ({
  name: "Every service starts, with what failed above put right by hand",
  run: async () => {
    const { cloud, terraform } = context,
      _helped = await cloud.recover?.(terraform),
      problem = await terraform.apply().then(
        () => null,
        (error) => error,
      );
    await cloud.restart?.(context);
    if (problem) throw problem;
    return `${(await terraform.resources()).length} resources`;
  },
});

const savedDatabaseNames = async (project) =>
  (await project.names("prod")).filter((name) =>
    /^CLOUD_DATABASE_(HOST|NAME|USER|PASSWORD|SSL)$/.test(name),
  );

const infisicalCheck = (context) => ({
  name: "Terraform saves the database settings in Infisical",
  run: async () => {
    const saved = await savedDatabaseNames(context.project);
    if (saved.length < 5) throw new Error(`Infisical holds only: ${saved.join(", ") || "none"}`);
    return saved.join(", ");
  },
});

/** Where the emulator differs: a port that is not 5432, and a password it does not set */
const finishDatabase = async ({ cloud, env, project, terraform }) => {
  const { port } = await cloud.database(terraform);
  await cloud.setPassword?.(terraform, PASSWORD);
  return port === 5432 ? null : project.save(env, { CLOUD_DATABASE_PORT: String(port) });
};

const connectCheck = (context) => ({
  name: "The app connects to the database on Terraform's settings alone",
  run: async () => {
    await finishDatabase(context);
    await evaluate(context, CONNECT, "connect");
    return "connected";
  },
});

const migrateCheck = (context) => ({
  name: "The release image migrates the database",
  required: true,
  run: async () => {
    await evaluate(context, MIGRATE, "migrate");
    return "through bin/web eval: no command is generated for it";
  },
});

const hostingCheck = (context) => ({
  name: "Every API answers from the cloud's container service",
  required: true,
  run: async () => {
    const { cloud } = context,
      answered = await forEachApi((name) =>
        waitFor(
          `the ${name} API`,
          async () => (await askApi(cloud, name, "/nodes")).status === 200 && name,
          120,
        ),
      );
    return answered.join(", ");
  },
});

/** Where the cloud's public address can be called on this computer */
const publicAddressCheck = (context) => ({
  name: "Every API answers at the release's public address",
  run: async () => {
    const { cloud, terraform } = context,
      answered = await forEachApi((name) =>
        waitFor(
          `the ${name} API at its public address`,
          async () => {
            const { status } = await cloud.askPublicly(terraform, name, "/nodes");
            return status === 200 && name;
          },
          90,
        ),
      );
    return answered.join(", ");
  },
});

const databaseCheck = (context) => ({
  name: "The API writes to and reads from the managed database",
  run: async () => {
    const { cloud } = context,
      title = `written ${Date.now()}`,
      note = { example1: 1, example2: title, example3: 1.5 },
      { status, body } = await askWeb(cloud, "/api/note", { method: "POST", json: note });
    if (status >= 300) throw new Error(`Writing answered ${status}: ${quote(body)}`);
    if (!(await notesTitled(context, title)).length) throw new Error("The note was not read back");
    return title;
  },
});

/** Adds what the web container said to a failure */
const withLogs =
  ({ containerOf }) =>
  async ({ message }) => {
    throw new Error(`${message}\n${await logsOf(await findContainer(containerOf("web")))}`);
  };

const queueCheck = (context) => ({
  name: `A message reaches its worker (${context.cloud.queueName})`,
  run: async () => {
    const title = `queued ${Date.now()}`,
      _sent = await send(context, { title }),
      began = Date.now();
    await waitFor(
      "the worker's note",
      async () => (await notesTitled(context, title)).length,
      60,
    ).catch(withLogs(context.cloud));
    return `delivered in ${Math.round((Date.now() - began) / 1000)} s`;
  },
});

const deadLetterCheck = (context) => ({
  name: "A failing message is retried, then dead-lettered",
  run: async () => {
    const { cloud, env } = context,
      before = await cloud.deadLetters(env);
    await attempt(() => cloud.hurryRetries(env));
    await send(context, { title: "fails", fail: true });
    await waitFor("a dead letter", async () => (await cloud.deadLetters(env)) > before, 45);
    return "in the dead-letter queue";
  },
});

const driftCheck = (context) => ({
  name: "A second plan changes nothing",
  run: async () => {
    const changes = await context.terraform.changes();
    if (changes.length) throw new Error(`Would change: ${changes.join(", ")}`);
    return "no changes";
  },
});

/** Removes a deployment whatever its own destroy refuses: images left, or a protected database */
const cleanUp = async ({ cloud, terraform }) => {
  await attempt(() => cloud.emptyRegistries?.(terraform));
  await cloud.removeProtected?.(terraform);
  return terraform.destroy();
};

const cleanUpCheck = (context) => ({
  name: "Everything the release made is removed",
  always: true,
  run: async () => {
    if (!(await context.terraform.resources()).length) return "nothing to do";
    await cleanUp(context);
    return "nothing left";
  },
});

/** Both envs of a release are often in one account */
const neighbourCheck = (context) => ({
  name: "The other env's queue fits beside this one in the same account",
  run: async () => {
    const { cloud, terraform, neighbour } = context,
      other = await neighbour(),
      { id } = await terraform.show(cloud.queueTarget),
      _applied = await other.apply([cloud.queueTarget]),
      { id: otherId } = await other.show(cloud.queueTarget);
    if (id === otherId) {
      await other.forget(cloud.queueTarget);
      throw new Error(`Both envs now own one queue: ${id}`);
    }
    await other.destroy();
    return "separate queues";
  },
});

/** Emulators let everyone in, so this reads who may call each API */
const publicCheck = (context) => ({
  name: "Anyone may call every API of a public release",
  run: async () => {
    const { cloud, terraform } = context,
      closed = await forEachApi(async (name) => {
        const callers = await cloud.callers(terraform, name);
        return callers.includes(cloud.anyone) ? "" : `${name}: ${callers.join(", ") || "nobody"}`;
      }),
      problems = closed.filter(Boolean);
    if (problems.length) throw new Error(`Only ${problems.join("; ")}`);
    return `${cloud.anyone} for ${Object.keys(APIS).join(", ")}`;
  },
});

const queueChecks = (context) => {
  if (!context.cloud.queue.handler) return [queueCheck(context)];
  const neighbours = context.neighbour ? [neighbourCheck(context)] : [];
  return [queueCheck(context), deadLetterCheck(context), ...neighbours];
};

/** Without Infisical a non-prod release has only what Terraform passes it */
const bootCheck = (context) => ({
  name: "The app starts without Infisical, on Terraform's settings alone",
  run: async () => {
    const settings = Object.entries(await containerEnv(context)),
      own = settings.filter(([name]) => !name.startsWith("INFISICAL_"));
    await runWeb(context, Object.fromEntries(own), ":ok", "boot");
    return "boots";
  },
});

/** Where a release does not deploy in one go yet, its steps only prepare what the checks look at */
const deploySteps = ({ cloud }, steps) =>
  cloud.deploysByHand ? steps.map((step) => ({ ...step, isSetup: true })) : steps;

const deployChecks = (context) => [
  ...deploySteps(context, [applyCheck(context), publishCheck(context)]),
  ...(context.env === "prod" ? [] : [bootCheck(context)]),
  ...(context.env === "prod" ? [infisicalCheck(context)] : []),
  connectCheck(context),
  migrateCheck(context),
  ...deploySteps(context, [deployedCheck(context)]),
  hostingCheck(context),
  publicCheck(context),
  ...(context.cloud.askPublicly ? [publicAddressCheck(context)] : []),
  databaseCheck(context),
  ...(context.cloud.deploysByHand ? [] : [driftCheck(context)]),
  ...queueChecks(context),
  cleanUpCheck(context),
];

export { cleanUp, deployChecks, variablesFor, saveSettings };
