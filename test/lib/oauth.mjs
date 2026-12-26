/**
 * A stand-in for every OAuth provider. The sample's provider files are pointed at it, and the
 * app's own sign-in code does the rest: state, code exchange, client login, PKCE and profile.
 *
 * Each provider answers with its own profile shape. The client login and the PKCE check are
 * enforced, so an app that sends them wrongly fails here as it would with the real provider.
 *
 * @module test/lib/oauth
 * @example
 * ```js
 * import { startOAuth, oauthKeys } from "./oauth.mjs";
 * const { port, close } = await startOAuth(4790);
 * ```
 */
import { createHash, randomUUID } from "node:crypto";
import { createServer } from "node:http";
import { escapeHtml } from "./html.mjs";

const email = (provider) => `${provider}.user@example.com`;

const PROVIDERS = {
  google: {
    label: "Google",
    profile: { id: "g-1", email: email("google"), name: "Google User", picture: "" },
  },
  github: {
    label: "GitHub",
    profile: { id: 2, login: "github-user", name: "GitHub User", email: null, avatar_url: "" },
  },
  microsoft: {
    label: "Microsoft",
    profile: { id: "m-3", displayName: "Microsoft User", mail: email("microsoft") },
  },
  discord: {
    label: "Discord",
    profile: {
      id: "4",
      username: "discord-user",
      global_name: "Discord User",
      email: email("discord"),
    },
  },
  linkedin: {
    label: "LinkedIn",
    profile: { sub: "l-5", email: email("linkedin"), name: "LinkedIn User" },
  },
  x: {
    label: "X",
    basic: true,
    pkce: true,
    profile: {
      data: { id: "6", name: "X User", username: "x_user", confirmed_email: email("x") },
    },
  },
  facebook: {
    label: "Facebook",
    profile: {
      id: "7",
      name: "Facebook User",
      email: email("facebook"),
      picture: { data: { url: "" } },
    },
  },
};

const clientId = (provider) => `${provider}-e2e-client`;
const clientSecret = (provider) => `${provider}-e2e-secret`;

/** The app reads each key from <PROVIDER>_CLIENT_ID and <PROVIDER>_CLIENT_SECRET */
const oauthKeys = () =>
  Object.fromEntries(
    Object.keys(PROVIDERS).flatMap((provider) => [
      [`${provider.toUpperCase()}_CLIENT_ID`, clientId(provider)],
      [`${provider.toUpperCase()}_CLIENT_SECRET`, clientSecret(provider)],
    ]),
  );

const consentPage = (label, next) => `<!doctype html><title>${label} (test)</title>
<body style="font-family:sans-serif;display:grid;place-items:center;height:90vh">
<main style="text-align:center"><h1>${label}</h1><p>Test sign-in page</p>
<a id="allow" href="${escapeHtml(next)}">Continue as ${label} User</a></main></body>`;

const json = (status, body) => ({ status, type: "application/json", body: JSON.stringify(body) });

const readBody = async (request) => {
  const chunks = await Array.fromAsync(request);
  return new URLSearchParams(Buffer.concat(chunks).toString());
};

const sentClient = ({ headers }, form) =>
  headers.authorization?.startsWith("Basic ")
    ? Buffer.from(headers.authorization.slice(6), "base64").toString()
    : `${form.get("client_id")}:${form.get("client_secret")}`;

const sha256 = (text) => createHash("sha256").update(text).digest("base64url");

/** Why the token request is refused, undefined when it is right */
const tokenProblem = ({ request, form, grant, name }) => {
  const { basic, pkce } = PROVIDERS[name],
    usesBasic = !!request.headers.authorization;
  return [
    [!grant || grant.name !== name, "invalid_grant"],
    [grant?.redirect !== form.get("redirect_uri"), "redirect_uri_mismatch"],
    [!!basic !== usesBasic, "wrong client authentication method"],
    [sentClient(request, form) !== `${clientId(name)}:${clientSecret(name)}`, "invalid_client"],
    [pkce && sha256(form.get("code_verifier") || "") !== grant?.challenge, "invalid PKCE verifier"],
  ].find(([wrong]) => wrong)?.[1];
};

const authorize = ({ name, query, grants }) => {
  const code = randomUUID(),
    next = new URL(query.get("redirect_uri"));
  if (query.get("client_id") !== clientId(name)) return json(400, { error: "invalid_client" });
  grants.set(code, {
    name,
    redirect: query.get("redirect_uri"),
    challenge: query.get("code_challenge"),
  });
  next.searchParams.set("code", code);
  next.searchParams.set("state", query.get("state"));
  return { status: 200, type: "text/html", body: consentPage(PROVIDERS[name].label, next.href) };
};

const token = async ({ name, request, grants }) => {
  const form = await readBody(request),
    code = form.get("code"),
    problem = tokenProblem({ request, form, grant: grants.get(code), name });
  grants.delete(code);
  return problem
    ? json(400, { error: problem })
    : json(200, { access_token: `${name}-token`, token_type: "bearer", expires_in: 3600 });
};

const signedIn =
  (answer) =>
  ({ name, request }) =>
    request.headers.authorization === `Bearer ${name}-token`
      ? json(200, answer(name))
      : json(401, { error: "invalid_token" });

const ROUTES = {
  authorize,
  token,
  user: signedIn((name) => PROVIDERS[name].profile),
  emails: signedIn((name) => [{ email: email(name), primary: true, verified: true }]),
};

/** Serves /<provider>/{authorize,token,user,emails}; each code works once */
const startOAuth = async (port) => {
  const grants = new Map(),
    server = createServer(async (request, response) => {
      const { pathname, searchParams: query } = new URL(request.url, `http://localhost:${port}`),
        [, name, action] = pathname.split("/"),
        route = PROVIDERS[name] && ROUTES[action],
        { status, type, body } = route
          ? await route({ name, request, query, grants })
          : json(404, { error: "not_found" });
      response.writeHead(status, { "content-type": type }).end(body);
    });
  await new Promise((resolve) => server.listen(port, resolve));
  return { port, close: () => server.close() };
};

export { PROVIDERS, startOAuth, oauthKeys };
