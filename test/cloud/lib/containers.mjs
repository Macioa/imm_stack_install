/**
 * Finds and reaches the containers an emulator started for a deployment. They are on Docker's own
 * network, which this computer can't always route to, so requests go through a small container there.
 *
 * @module test/cloud/lib/containers
 * @example
 * ```js
 * import { findContainer, askInside, runInside } from "./containers.mjs";
 * const web = await findContainer(/ecs-.*-web$/);
 * const { status, body } = await askInside(web, 4000, "/nodes");
 * ```
 */
import { docker, run } from "./exec.mjs";

const CURL = "curlimages/curl:8.15.0";
const STATUS_LINE = "\n#status ";

/** The newest running container whose image or name matches */
const findContainer = async (pattern) => {
  const listed = await docker(["ps", "--no-trunc", "--format", "{{.ID}} {{.Image}} {{.Names}}"]),
    line = listed.split("\n").find((entry) => pattern.test(entry)) || "",
    [id] = line.split(" ");
  if (!id) throw new Error(`No running container for ${pattern}`);
  return id;
};

const headerArgs = (headers) =>
  Object.entries(headers).flatMap(([name, value]) => ["-H", `${name}: ${value}`]);

const parsed = (text) => {
  try {
    return JSON.parse(text);
  } catch {
    return text;
  }
};

const addressOf = (container) =>
  docker([
    ...["inspect", container, "--format"],
    "{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}",
  ]).then((addresses) => addresses.split(" ")[0]);

/** Asks from inside the container's own network, as a load balancer beside it would */
const askInside = async (
  container,
  port,
  path,
  { method = "GET", scheme = "http", json, headers = {} } = {},
) => {
  const sent = json ? ["-H", "content-type: application/json", "-d", JSON.stringify(json)] : [],
    output = await docker([
      ...["run", "--rm", "--network", `container:${container}`, CURL],
      ...["-sSk", "--max-time", "20", "-X", method, "-w", `${STATUS_LINE}%{http_code}`],
      ...headerArgs({ accept: "application/json", ...headers }),
      ...[...sent, `${scheme}://localhost:${port}${path}`],
    ]),
    [text, status] = output.split(STATUS_LINE);
  return { status: Number(status), body: parsed(text) };
};

/** Runs a release image once, with the settings its deployed copy has */
const runImage = (image, env, command, { hosts = {}, ...options } = {}) =>
  docker(
    [
      ...["run", "--rm", "--add-host", "host.docker.internal:host-gateway"],
      ...Object.entries(hosts).flatMap(([name, address]) => ["--add-host", `${name}:${address}`]),
      ...Object.keys(env).flatMap((name) => ["-e", name]),
      ...[image, ...command],
    ],
    { env, ...options },
  );

/** Elixir logs to both outputs */
const logsOf = (container) =>
  run("sh", ["-c", `docker logs --tail 25 ${container} 2>&1`], { log: "docker" });

/** The authority that signed a database's certificate: the last one the server sends */
const databaseAuthority = async (host, port) => {
  const sent = await docker([
      ...["run", "--rm", "--entrypoint", "sh", "imm_cloud_postgres:17", "-c"],
      `openssl s_client -starttls postgres -showcerts -connect ${host}:${port} </dev/null 2>/dev/null`,
    ]),
    certificates = sent.match(/-----BEGIN CERTIFICATE-----[^]*?-----END CERTIFICATE-----/g) || [];
  if (!certificates.length) throw new Error(`${host}:${port} sent no certificate`);
  return certificates.at(-1);
};

export { addressOf, findContainer, askInside, logsOf, runImage, databaseAuthority };
