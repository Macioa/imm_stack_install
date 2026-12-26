/**
 * GCP on floci-gcp: Cloud Run, Cloud SQL and Pub/Sub. Artifact Registry, global addresses and
 * Service Networking are records in gcp_stand_in.mjs, since floci-gcp has none of them.
 *
 * @module test/cloud/lib/clouds/gcp
 * @example
 * ```js
 * import { gcp } from "./clouds/gcp.mjs";
 * const stop = await gcp.prepare();
 * ```
 */
import { attempt, docker } from "../exec.mjs";
import { startStandIn, STAND_IN_PORT } from "../gcp_stand_in.mjs";
import { expectOk, request } from "../http.mjs";
import { IMAGES, IMAGE_TAG, trustedName } from "../sample.mjs";

const EMULATOR = "http://localhost:4588";
/** The same emulator, from a container, and the stand-in for what it lacks */
const INSIDE = "http://host.docker.internal:4588";
const STAND_IN = `http://host.docker.internal:${STAND_IN_PORT}`;
const PROJECT = "floci-local";

const ENDPOINTS = {
  artifact_registry: `${STAND_IN}/v1/`,
  cloud_billing: `${STAND_IN}/`,
  cloud_run_v2: `${STAND_IN}/v2/`,
  compute: `${STAND_IN}/compute/v1/`,
  iam: `${INSIDE}/`,
  iam_beta: `${INSIDE}/v1/`,
  pubsub: `${STAND_IN}/v1/`,
  resource_manager: `${INSIDE}/`,
  service_networking: `${STAND_IN}/`,
  service_usage: `${INSIDE}/`,
  sql: `${STAND_IN}/sql/v1beta4/`,
};

const override = `provider "google" {
  project               = "${PROJECT}"
  region                = var.region
  user_project_override = false
${Object.entries(ENDPOINTS)
  .map(([name, url]) => `  ${name}_custom_endpoint = "${url}"`)
  .join("\n")}
}
`;

const NETWORKS = `/compute/v1/projects/${PROJECT}`;

/** What a real account has before any Terraform: a project, its network and a subnetwork */
const ACCOUNT = [
  ["/v1/projects", { projectId: PROJECT, name: PROJECT }],
  [`${NETWORKS}/global/networks`, { name: "default", autoCreateSubnetworks: false }],
  [
    `${NETWORKS}/regions/us-central1/subnetworks`,
    {
      name: "default",
      ipCidrRange: "10.128.0.0/20",
      network: `projects/${PROJECT}/global/networks/default`,
    },
  ],
];

/** One after another, as each needs the one before; made already on a running emulator */
const makeAccount = () =>
  ACCOUNT.reduce(async (earlier, [path, json]) => {
    await earlier;
    return attempt(() => expectOk(`${EMULATOR}${path}`, { method: "POST", json }));
  }, Promise.resolve());

const protectedPath = async (terraform, address) => {
  const [type] = address.split("."),
    { id, name } = await terraform.show(address);
  switch (type) {
    case "google_cloud_run_v2_service":
      return `${EMULATOR}/v2/${id}`;
    case "google_sql_database_instance":
      return `${EMULATOR}/sql/v1beta4/projects/${PROJECT}/instances/${name}`;
    default:
      return "";
  }
};

/** What destroy refuses, removed through the API: its services and, with it, its database */
const removeByHand = async (terraform, pattern) => {
  const held = (await terraform.resources()).filter((address) => pattern.test(address)),
    paths = await Promise.all(held.map((address) => protectedPath(terraform, address)));
  await Promise.all(
    paths.filter(Boolean).map((path) => attempt(() => request(path, { method: "DELETE" }))),
  );
  return held.length ? terraform.forget(...held) : null;
};

const SUBSCRIPTIONS = `${EMULATOR}/v1/projects/${PROJECT}/subscriptions`;

/** Pub/Sub has no count to ask for, so waiting messages are pulled without acknowledging them */
const deadLetters = async (env) => {
  const { receivedMessages = [] } = await expectOk(`${SUBSCRIPTIONS}/${env}-jobs-dlq:pull`, {
    method: "POST",
    json: { maxMessages: 100, returnImmediately: true },
  });
  return receivedMessages.length;
};

const database = async (terraform) => {
  const { private_ip_address } = await terraform.show("google_sql_database_instance.cloud_db");
  return { host: private_ip_address, port: 5432 };
};

/** floci-gcp starts every server with the password postgres, and only records the one it is given */
const setPassword = async (terraform, password) => {
  const { host } = await database(terraform);
  return docker([
    ...["run", "--rm", "-e", "PGPASSWORD=postgres", "imm_cloud_postgres:17", "psql"],
    ...["-h", host, "-U", "postgres", "-c", `ALTER USER postgres PASSWORD '${password}'`],
  ]);
};

/** Who may call an API */
const callers = async (terraform, name) => {
  const { id } = await terraform.show(`google_cloud_run_v2_service.${name}`),
    { bindings = [] } = await expectOk(`http://localhost:${STAND_IN_PORT}/v2/${id}:getIamPolicy`);
  return bindings
    .filter(({ role }) => role === "roles/run.invoker")
    .flatMap(({ members }) => members);
};

const gcp = {
  name: "gcp",
  title: "GCP (floci-gcp)",
  queue: { handler: "google_pubsub", processOn: "cloud_run" },
  queueName: "Pub/Sub and Cloud Run",
  override,
  terraform: { env: { GOOGLE_OAUTH_ACCESS_TOKEN: "test" } },
  deploysByHand: true,
  firstTargets: ["google_artifact_registry_repository.images", "google_sql_user.cloud_db"],
  removeProtected: (terraform) =>
    removeByHand(terraform, /^google_(cloud_run_v2_service|sql_\w+)\./),
  recover: (terraform) => removeByHand(terraform, /^google_cloud_run_v2_service\./),
  queueTarget: "google_pubsub_topic.jobs",
  settings: { CLOUD_TEST_PUBSUB: INSIDE },
  prepare: async () => {
    const { stop } = await startStandIn();
    await makeAccount();
    return stop;
  },
  /** There is no registry to push to: the name Terraform gives an image is found on this computer */
  publishImages: async (terraform) => {
    const { location, project, repository_id } = await terraform.show(
        "google_artifact_registry_repository.images",
      ),
      registry = `${location}-docker.pkg.dev/${project}/${repository_id}`;
    return Promise.all(
      IMAGES.map((component) =>
        docker(["tag", trustedName("gcp", component), `${registry}/${component}:${IMAGE_TAG}`]),
      ),
    );
  },
  database,
  setPassword,
  containerOf: (name) => new RegExp(`docker\\.pkg\\.dev\\S*/${name}:run-`),
  webResource: "google_cloud_run_v2_service.web",
  webEnv: ({ template }) => template[0].containers[0].env,
  anyone: "allUsers",
  callers,
  deadLetters,
};

export { gcp };
