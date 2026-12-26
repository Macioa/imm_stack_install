/**
 * Azure on floci-az: Container Apps, Container Registry, Postgres Flexible Server and Service Bus.
 * The emulator records scale rules without following them, so the worker keeps one copy running.
 *
 * @module test/cloud/lib/clouds/azure
 * @example
 * ```js
 * import { azure } from "./clouds/azure.mjs";
 * const { terraform } = azure;
 * ```
 */
import { attempt, docker } from "../exec.mjs";
import { expectOk } from "../http.mjs";
import { addressOf, findContainer } from "../containers.mjs";
import { IMAGES, IMAGE_TAG, trustedName } from "../sample.mjs";

const EMULATOR = "http://localhost:4577";
const VERSION = "api-version=2025-07-01";
const HOST = "host.docker.internal:4577";

const override = `provider "azurerm" {
  features {}
  use_cli         = false
  environment     = "stack"
  metadata_host   = "${HOST}"
  subscription_id = var.subscription_id
  tenant_id       = "00000000-0000-0000-0000-000000000002"
  client_id       = "11111111-1111-1111-1111-111111111111"
  client_secret   = "floci-az-dev-secret"
}

# The generated name is short, and names are one list for all of Azure: it may be a stranger's
resource "azurerm_container_registry" "app" {
  name = "immcloudemulatortest"
}
`;

const SUBSCRIPTION = "00000000-0000-0000-0000-000000000001";
const APPS = "providers/Microsoft.App/containerApps";
const NAMESPACES = "providers/Microsoft.ServiceBus/namespaces";
const BUS = "api-version=2021-11-01";

const pushImage = async (terraform, component) => {
  const { login_server, id } = await terraform.show("azurerm_container_registry.app"),
    { properties } = await (await fetch(`${EMULATOR}${id}?api-version=2023-07-01`)).json(),
    [registry] = login_server.split("."),
    local = `localhost:${properties.localPort}/${registry}/${component}:${IMAGE_TAG}`;
  await docker(["tag", trustedName("azure", component), local]);
  await docker(["push", local], { log: "push_azure" });
  return docker([
    "tag",
    trustedName("azure", component),
    `${login_server}/${component}:${IMAGE_TAG}`,
  ]);
};

const containerOf = (name) => new RegExp(`azurecr\\.io/${name}:run-`);

/** The addresses an API with an external ingress takes calls from */
const callers = async (terraform, name) => {
  const { id } = await terraform.show(`azurerm_container_app.${name}`),
    { properties } = await expectOk(`${EMULATOR}${id}?${VERSION}`),
    { external, ipSecurityRestrictions = [] } = properties.configuration.ingress;
  return external ? ipSecurityRestrictions.map(({ ipAddressRange }) => ipAddressRange) : [];
};

const DATABASE = /imm_cloud_postgres:17 .*floci-az|floci-az-(pg|postgres)/;

const database = async (terraform) => {
  const { fqdn } = await terraform.show("azurerm_postgresql_flexible_server.cloud_db");
  return { host: fqdn, port: 5432, address: await addressOf(await findContainer(DATABASE)) };
};

/** The apps that run: some may have failed to start */
const findApps = async () => {
  const found = await Promise.all(
    IMAGES.map((component) => attempt(() => findContainer(containerOf(component)))),
  );
  return found.filter(Boolean);
};

/** The emulator has no private DNS zone, so the database's name goes in each app's hosts file */
const restart = async ({ terraform }) => {
  const { host, address } = await database(terraform),
    apps = await findApps();
  await docker(["restart", ...apps]);
  return Promise.all(
    apps.map((app) =>
      docker(["exec", "-u", "root", app, "sh", "-c", `echo "${address} ${host}" >> /etc/hosts`]),
    ),
  );
};

/** Failed apps exist without being in Terraform's state, which stops both apply and destroy */
const removeApps = async (terraform) => {
  const held = (await terraform.resources()).filter((address) =>
      address.startsWith("azurerm_container_app."),
    ),
    { id } = await terraform.show("azurerm_resource_group.app"),
    { value } = await expectOk(`${EMULATOR}${id}/${APPS}?${VERSION}`),
    removed = value.map((app) =>
      expectOk(`${EMULATOR}${id}/${APPS}/${app.name}?${VERSION}`, { method: "DELETE" }),
    );
  await Promise.all(removed);
  return held.length ? terraform.forget(...held) : null;
};

/** Only a failed first apply needs it: apps Terraform owns are left alone */
const recover = async (terraform) => {
  const owned = (await terraform.resources()).filter((address) =>
    address.startsWith("azurerm_container_app."),
  );
  return owned.length === IMAGES.length ? null : removeApps(terraform);
};

const deadLetters = async (env) => {
  const { value } = await expectOk(
      `${EMULATOR}/subscriptions/${SUBSCRIPTION}/${NAMESPACES}?${BUS}`,
    ),
    { id } = value.find(({ name }) => name.startsWith(`${env}-`)),
    { properties } = await expectOk(`${EMULATOR}${id}/queues/${env}-jobs?${BUS}`);
  return properties.countDetails.deadLetterMessageCount;
};

const azure = {
  name: "azure",
  title: "Azure (floci-az)",
  queue: { handler: "service_bus", processOn: "container_app" },
  queueName: "Service Bus and Container Apps",
  queueTarget: "azurerm_servicebus_queue.jobs",
  deadLetters,
  override,
  terraform: { env: { SSL_CERT_DIR: "/release" } },
  variables: {
    subscription_id: SUBSCRIPTION,
    announce_worker_min_replicas: 1,
  },
  deploysByHand: true,
  firstTargets: [
    "azurerm_container_registry.app",
    "azurerm_postgresql_flexible_server_database.cloud_db",
  ],
  settings: { CLOUD_TEST_SERVICE_BUS: "host.docker.internal" },
  certificate: `${EMULATOR}/_floci/tls-cert`,
  prepare: async () => () => null,
  publishImages: (terraform) =>
    Promise.all(IMAGES.map((component) => pushImage(terraform, component))),
  database,
  restart,
  recover,
  removeProtected: removeApps,
  containerOf,
  anyone: "0.0.0.0/0",
  callers,
  webResource: "azurerm_container_app.web",
  webEnv: ({ template }) => template[0].container[0].env,
  authorities: "/etc/ssl/certs/ca-certificates.crt",
};

export { azure };
