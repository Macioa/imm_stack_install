/**
 * The edits a developer would make to the generated sample, then its database and its server.
 *
 * - Home shows each entity's demo and a button per queue
 * - each worker saves an announcement, so a finished job can be seen in the browser
 * - the OAuth providers point at the stand-in from oauth.mjs
 *
 * @module test/lib/project
 * @example
 * ```js
 * import { prepareProject, setupDatabase, startApp } from "./project.mjs";
 * prepareProject({ oauthPort });
 * await setupDatabase(env);
 * const { uiUrl, stopApp } = await startApp(env);
 * ```
 */
import { readdirSync, readFileSync, writeFileSync } from "node:fs";
import { setTimeout as sleep } from "node:timers/promises";
import { join } from "node:path";
import { stripVTControlCharacters } from "node:util";
import { swap } from "./entities.mjs";
import { run, start, stopApp, tail } from "./exec.mjs";
import { APP, PROJECT_DIR } from "./paths.mjs";
import { seedsFile } from "./seeds.mjs";

const app = (name, ...parts) => join(PROJECT_DIR, "apps", name ? `${APP}_${name}` : APP, ...parts);

const edit = (file, change) => writeFileSync(file, change(readFileSync(file, "utf8")));

const SEEDS = app("auth_db", "priv", "auth_repo", "seeds.exs");
const COMPONENTS = app("", "lib", "typescript", "components");

const PANEL_TITLES = {
  announcement: "Announcements",
  report: "Reports (need an access tag)",
  invoice: "Invoices (owned by an account)",
};

const demo = (entity) => `${entity[0].toUpperCase()}${entity.slice(1)}Demo`;

const demoImport = (entity) => `import { ${demo(entity)} } from "./${entity}";`;

const demoPanel = (entity) => `    <section className="panel" data-testid="${entity}">
      <h2 className="panel-title">${PANEL_TITLES[entity]}</h2>
      <${demo(entity)} />
    </section>`;

const panelsFile = (entities, queues) => `/**
 * The end-to-end test's page: one panel per entity and a button per queue.
 *
 * @module components/E2EPanels
 * @example
 * \`\`\`tsx
 * <E2EPanels />;
 * \`\`\`
 */
import { useState } from "react";
import { Request } from "../requests";
${entities.map(demoImport).join("\n")}

const QUEUES: string[] = ${JSON.stringify(queues)};

const sendMessage = (queue: string) =>
  Request.API({
    name: \`send-\${queue}\`,
    route: \`e2e/queue/\${queue}\`,
    options: { method: "POST", body: JSON.stringify({ title: \`Made by the \${queue} worker\` }) },
  });

const Queues = () => {
  const [sent, setSent] = useState("");
  return (
    <section className="panel" data-testid="queues">
      <h2 className="panel-title">Queues</h2>
      {QUEUES.map((queue) => (
        <button
          key={queue}
          type="button"
          className="form-submit-btn"
          onClick={() => sendMessage(queue).then(() => setSent(queue))}
        >
          Send to {queue}
        </button>
      ))}
      {sent && <p className="muted">Sent to {sent}</p>}
    </section>
  );
};

export const E2EPanels = () => (
  <main className="sections">
    {QUEUES.length > 0 && <Queues />}
${entities.map(demoPanel).join("\n")}
  </main>
);
`;

const QUEUE_CONTROLLER = `defmodule SampleWeb.E2EQueueController do
  @moduledoc "The end-to-end test's button: puts one message on a queue."
  use SampleWeb, :controller

  def create(conn, %{"id" => id, "title" => title}) do
    ImmQueue.send(id, %{payload: %{"title" => title}})
    conn |> put_status(:accepted) |> json(%{data: %{sent: id}})
  end
end
`;

const addPanelsToHome = (entities, queues = []) => {
  writeFileSync(join(COMPONENTS, "E2EPanels.tsx"), panelsFile(entities, queues));
  edit(join(COMPONENTS, "Home.tsx"), (content) =>
    swap(
      swap(content, '<main className="sections"></main>', "<E2EPanels />"),
      'import "./styles.css";',
      'import { E2EPanels } from "./E2EPanels";\nimport "./styles.css";',
    ),
  );
};

const addQueueRoute = () => {
  writeFileSync(
    app("web", "lib", `${APP}_web`, "controllers", "e2e_queue_controller.ex"),
    QUEUE_CONTROLLER,
  );
  edit(app("web", "lib", `${APP}_web`, "router.ex"), (content) =>
    swap(
      content,
      /^ {2}scope "\/api", SampleWeb do\n {4}pipe_through\(:api\)$/m,
      (scope) => `${scope}\n    post("/e2e/queue/:id", E2EQueueController, :create)`,
    ),
  );
};

/** A finished job leaves an announcement behind */
const saveFromWorker = (worker) =>
  edit(app(`${worker}_worker`, "lib", `${APP}_${worker}_worker.ex`), (content) =>
    swap(
      content,
      /\n {4}:ok\n/,
      `\n    Sample.AnnouncementContext.create_announcement(%{"title" => payload["title"], "body" => "Saved by a worker"})\n`,
    ),
  );

const PROVIDER_URL = /(authorize|token|user|emails)_url:\s*"[^"]*"/g;

const pointAt = (base) => (content) =>
  content.replace(PROVIDER_URL, (_url, action) => `${action}_url: "${base}/${action}"`);

const pointProvidersAt = (port) => {
  const dir = app("auth", "lib", `${APP}_auth`, "oauth", "providers");
  readdirSync(dir).forEach((file) =>
    edit(join(dir, file), pointAt(`http://localhost:${port}/${file.replace(".ex", "")}`)),
  );
};

const preparePublicPage = () => addPanelsToHome(["announcement"]);

const prepareProject = ({ oauthPort }) => {
  addPanelsToHome(Object.keys(PANEL_TITLES), ["jobs", "news"]);
  addQueueRoute();
  ["announce", "publish_news"].forEach(saveFromWorker);
  writeFileSync(SEEDS, seedsFile());
  pointProvidersAt(oauthPort);
};

const mix = (args, log, env) => run("mix", args, { cwd: PROJECT_DIR, log, env });

/** A new database every time: migrations, then the seed data */
const setupDatabase = async (env, { seed = true } = {}) => {
  await mix(["compile"], "compile", env);
  await mix(["ecto.drop", "--force", "--quiet", "--no-compile"], "db_drop", env);
  await mix(["ecto.create", "--quiet", "--no-compile"], "db_create", env);
  await mix(["ecto.migrate", "--no-compile"], "db_migrate", env);
  return seed && mix(["run", "--no-compile", "--no-start", SEEDS], "db_seed", env);
};

const VITE_URL = /Local:\s+(http\S+)/g;

/** Every UI's dev address so far, in the order they started */
const viteUrls = (file) =>
  [...stripVTControlCharacters(readFileSync(file, "utf8")).matchAll(VITE_URL)].map(
    ([_line, url]) => url,
  );

const answers = (url) =>
  fetch(url).then(
    ({ ok }) => ok,
    () => false,
  );

/** The UI's address once the API, the auth app and the UI all answer, null until then */
const readyUrl = async ({ file, env }) => {
  const { PORT, AUTH_PORT } = env,
    [uiUrl] = viteUrls(file),
    up = await Promise.all(
      [
        uiUrl || "",
        `http://localhost:${PORT}/nodes`,
        ...(AUTH_PORT ? [`http://localhost:${AUTH_PORT}/api/oauth/providers`] : []),
      ].map(answers),
    );
  return up.every(Boolean) ? uiUrl : null;
};

const waitUntilReady = async (server, deadline = Date.now() + 5 * 60_000) => {
  const url = await readyUrl(server);
  if (url) return url;
  if (Date.now() > deadline) throw new Error(`The app did not start\n${tail(server.file)}`);
  await sleep(1000);
  return waitUntilReady(server, deadline);
};

const PHOENIX = ["mix", "phx.server"];

const startApp = async (env, [command, ...args] = PHOENIX) => {
  const { child, file } = start(command, args, {
      cwd: PROJECT_DIR,
      log: "server",
      env: { ...env, NO_BROWSER: "1" },
    }),
    stopThis = () => stopApp(child);
  try {
    return { uiUrl: await waitUntilReady({ file, env }), file, stopApp: stopThis };
  } catch (error) {
    await stopThis();
    throw error;
  }
};

export {
  SEEDS,
  app,
  edit,
  mix,
  addPanelsToHome,
  addQueueRoute,
  answers,
  saveFromWorker,
  preparePublicPage,
  prepareProject,
  setupDatabase,
  startApp,
  viteUrls,
};
