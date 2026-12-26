/**
 * Stands in for the Google APIs floci-gcp does not emulate, so the generated Terraform runs unedited:
 * Artifact Registry repositories, global addresses, Service Networking connections and billing. They are
 * records in memory: created, read back and deleted, nothing more. A result that rests on them says
 * so in the report. Permissions on Pub/Sub subscriptions and Cloud Run services are records too.
 * Google's Terraform provider has one address for all of Compute, so every other Compute request is
 * passed on to floci-gcp. So is Cloud Run, and Cloud SQL, whose path the provider doubles when the
 * address is not https; a database's answer gets the authority that signed its certificate.
 *
 * @module test/cloud/lib/gcp_stand_in
 * @example
 * ```js
 * import { startStandIn } from "./gcp_stand_in.mjs";
 * const { stop } = await startStandIn();
 * ```
 */
import { createServer } from "node:http";
import { databaseAuthority } from "./containers.mjs";
import { attempt } from "./exec.mjs";

const PORT = 4589;
const EMULATOR = "http://localhost:4588";
const REGISTRY = /^\/v1\/(projects\/[^/]+\/locations\/[^/]+\/repositories)(?:\/([^/?]+))?/;
const ADDRESS = /^\/compute\/v1\/(projects\/[^/]+\/global\/addresses)(?:\/([^/?]+))?/;
const CONNECTIONS = /^\/v1\/services\/([^/]+)\/connections/;

const finished = (response) => ({ name: "operations/done", done: true, response });

const finishedCompute = (targetLink) => ({
  kind: "compute#operation",
  name: "operation-done",
  status: "DONE",
  targetLink,
});

const missing = { error: { code: 404, message: "not found", status: "NOT_FOUND" } };

const answer = (found) => (found ? [200, found] : [404, missing]);

const registry = ({ store, method, url, body }) => {
  const [_path, parent, id] = url.pathname.match(REGISTRY),
    name = `${parent}/${id || url.searchParams.get("repository_id")}`;
  switch (method) {
    case "POST":
      store.set(name, { ...body, name, createTime: "2026-01-01T00:00:00Z" });
      return [200, finished(store.get(name))];
    case "DELETE":
      store.delete(name);
      return [200, finished({})];
    default:
      return answer(store.get(name));
  }
};

/** A POST with an id is setLabels: it adds to the record */
const address = ({ store, method, url, body }) => {
  const [_path, parent, id] = url.pathname.match(ADDRESS),
    name = `${parent}/${id || body.name}`,
    selfLink = `http://host.docker.internal:${PORT}/compute/v1/${name}`;
  switch (method) {
    case "POST":
      store.set(name, {
        ...store.get(name),
        ...body,
        selfLink,
        address: "10.99.0.0",
        status: "RESERVED",
      });
      return [200, finishedCompute(selfLink)];
    case "DELETE":
      store.delete(name);
      return [200, finishedCompute(selfLink)];
    default:
      return answer(store.get(name));
  }
};

/** Deleting is a POST to the connection's own name */
const connection = ({ store, method, url, body }) => {
  const [name] = url.pathname.match(CONNECTIONS),
    deletes = method === "POST" && name !== url.pathname;
  switch (deletes ? "DELETE" : method) {
    case "GET":
      return [200, { connections: [store.get(name)].filter(Boolean) }];
    case "DELETE":
      store.delete(name);
      return [200, finished({})];
    default:
      store.set(name, { peering: "servicenetworking-googleapis-com", ...body });
      return [200, finished(store.get(name))];
  }
};

const billing = () => [200, { billingEnabled: true, billingAccountName: "" }];

/** Who may use a subscription or a service: kept as given, never enforced */
const policy = ({ store, url, body }) => {
  const [name, action] = url.pathname.split(":");
  if (action === "setIamPolicy") store.set(name, { etag: "stand-in", ...body.policy });
  return [200, store.get(name) || { etag: "stand-in", version: 1, bindings: [] }];
};

/** Operations started here are named by finishedCompute and finished, and are already done */
const operation = ({ url }) => [200, finishedCompute(url.href)];

/** A database with no public address: Google calls its address private, floci-gcp primary */
const asPrivate = (text) => JSON.parse(text.replaceAll('"type":"PRIMARY"', '"type":"PRIVATE"'));

/** Google sets the password of a user that exists; floci-gcp refuses to make one again */
const SQL_USERS = /\/users$/;

/** The authority of the database at an instance's address, which floci-gcp does not know */
const INSTANCE = /\/instances\/[^/]+$/;

const withAuthority = async (instance) => {
  const [address] = instance.ipAddresses || [],
    cert = address && (await attempt(() => databaseAuthority(address.ipAddress, 5432)));
  return cert ? { ...instance, serverCaCert: { ...instance.serverCaCert, cert } } : instance;
};

const askEmulator = ({ method, path, search, body }) =>
  fetch(`${EMULATOR}${path}${search}`, {
    method,
    headers: { "content-type": "application/json" },
    ...(method === "GET" ? {} : { body: JSON.stringify(body) }),
  });

const passOn = async ({ method, url, body }) => {
  const path = url.pathname.replace(/^(\/sql\/v1beta4)\1/, "$1"),
    first = await askEmulator({ method, path, search: url.search, body }),
    exists = first.status === 409 && SQL_USERS.test(path),
    search = `?name=${encodeURIComponent(body.name)}`,
    response = exists ? await askEmulator({ method: "PUT", path, search, body }) : first,
    answered = asPrivate(await response.text()),
    isInstance = method === "GET" && INSTANCE.test(path);
  return [response.status, isInstance ? await withAuthority(answered) : answered];
};

const ROUTES = [
  [REGISTRY, registry],
  [ADDRESS, address],
  [CONNECTIONS, connection],
  [/\/billingInfo$/, billing],
  [/\/operations\/(operation-)?done$/, operation],
  [/\/(subscriptions|services)\/[^/]+:(get|set)IamPolicy$/, policy],
  [/^\/(compute|sql|v2)\/|\/(topics|subscriptions|snapshots)\b/, passOn],
];

const readBody = async (incoming) => {
  const chunks = await incoming.toArray();
  return chunks.length ? JSON.parse(Buffer.concat(chunks).toString()) : {};
};

const handle = async (store, incoming, response) => {
  const url = new URL(incoming.url, `http://localhost:${PORT}`),
    [_pattern, route = () => [404, missing]] =
      ROUTES.find(([pattern]) => pattern.test(url.pathname)) || [],
    body = await readBody(incoming),
    [status, content] = await route({ store, method: incoming.method, url, body });
  response.writeHead(status, { "content-type": "application/json" });
  response.end(JSON.stringify(content));
};

const startStandIn = () =>
  new Promise((ready, fail) => {
    const store = new Map(),
      server = createServer((incoming, response) => handle(store, incoming, response));
    server.on("error", fail);
    server.listen(PORT, "127.0.0.1", () => ready({ stop: () => server.close() }));
  });

export { startStandIn, PORT as STAND_IN_PORT };
