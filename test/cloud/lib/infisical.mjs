/**
 * A local Infisical (install/infisical.compose.yaml) with one project per cloud, and the machine
 * identity Terraform and the containers log in with. Its login is kept in .work.
 *
 * @module test/cloud/lib/infisical
 * @example
 * ```js
 * import { startInfisical, projectFor } from "./infisical.mjs";
 * const infisical = await startInfisical();
 * const project = await projectFor(infisical, "aws");
 * await project.save("staging", { SECRET_KEY_BASE: "..." });
 * ```
 */
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { TEST_DIR, WORK_DIR, docker, waitFor } from "./exec.mjs";
import { expectOk, request } from "./http.mjs";

/** One address for this computer and for containers */
const SITE = "http://host.docker.internal:8799";
const LOCAL = "http://localhost:8799";
const LOGIN_FILE = join(WORK_DIR, "infisical.json");
const COMPOSE_FILE = join(TEST_DIR, "install", "infisical.compose.yaml");

const ADMIN = {
  email: "cloud@localhost.test",
  password: "local-cloud-tests-1",
  organization: "cloud",
};

const bootstrap = async () => {
  if (existsSync(LOGIN_FILE)) return JSON.parse(readFileSync(LOGIN_FILE, "utf8"));
  const login = await expectOk(`${LOCAL}/api/v1/admin/bootstrap`, { method: "POST", json: ADMIN });
  writeFileSync(LOGIN_FILE, JSON.stringify(login));
  return login;
};

const startInfisical = async () => {
  await docker(["compose", "-f", COMPOSE_FILE, "up", "-d", "--wait"], { log: "infisical" });
  await waitFor(
    "Infisical",
    async () => (await request(`${LOCAL}/api/status`)).status === 200,
    120,
  );
  const { identity, organization } = await bootstrap(),
    { credentials } = identity,
    headers = { authorization: `Bearer ${credentials.token}` },
    call = (method, path, json) => expectOk(`${LOCAL}/api${path}`, { method, json, headers });
  return { call, organizationId: organization.id };
};

/** Stopped, not deleted: the next start keeps its projects and login */
const stopInfisical = () => docker(["compose", "-f", COMPOSE_FILE, "stop"], { log: "infisical" });

/** The login a release gets: read and write, since Terraform saves database settings in prod */
const makeIdentity = async ({ call, organizationId }, projectId, name) => {
  const { identity } = await call("POST", "/v1/identities", {
      name,
      organizationId,
      role: "member",
    }),
    login = `/v1/auth/universal-auth/identities/${identity.id}`,
    { identityUniversalAuth } = await call("POST", login, {}),
    { clientSecret } = await call("POST", `${login}/client-secrets`, {});
  await call("POST", `/v2/workspace/${projectId}/identity-memberships/${identity.id}`, {
    role: "admin",
  });
  return { clientId: identityUniversalAuth.clientId, clientSecret };
};

const projectFor = async (infisical, cloud) => {
  const { call } = infisical,
    name = `${cloud}-${Date.now()}`,
    { project } = await call("POST", "/v2/workspace", { projectName: name }),
    login = await makeIdentity(infisical, project.id, name),
    saveOne = (environment, key, secretValue) =>
      call("POST", `/v3/secrets/raw/${key}`, {
        workspaceId: project.id,
        environment,
        secretPath: "/",
        secretValue,
      }),
    save = (environment, secrets) =>
      Promise.all(Object.entries(secrets).map(([key, value]) => saveOne(environment, key, value))),
    /** Key names only, whatever folder they are in */
    names = async (environment) => {
      const { secrets } = await call(
        "GET",
        `/v3/secrets/raw?workspaceId=${project.id}&environment=${environment}&recursive=true`,
      );
      return secrets.map(({ secretKey }) => secretKey).sort();
    },
    remove = () => call("DELETE", `/v1/workspace/${project.id}`);
  return { id: project.id, site: SITE, ...login, save, names, remove };
};

export { LOCAL, startInfisical, stopInfisical, projectFor };
