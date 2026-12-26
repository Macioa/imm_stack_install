/**
 * The local suite's edits to its sample, its settings, and starting it as one node of a cluster.
 *
 * - Home shows the entities, a button per queue and the chat channel
 * - each worker saves an announcement, so a finished job can be seen in the browser
 * - email always goes to Mailpit, the local inbox, even once an email key is in Infisical
 * - code reloading is off, so a request never waits for the app to look for changed files
 * - the log stream is only on where Kafka's port is set, which is in its own check
 *
 * @module test/lib/local/project
 * @example
 * ```js
 * import { prepareLocal, localEnv, startFirstNode } from "./project.mjs";
 * prepareLocal();
 * const { uiUrl, stopApp } = await startFirstNode(localEnv(services));
 * ```
 */
import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import { swap } from "../entities.mjs";
import { run, start, stop } from "../exec.mjs";
import { APP, PROJECT_DIR } from "../paths.mjs";
import {
  SEEDS,
  addPanelsToHome,
  addQueueRoute,
  app,
  edit,
  saveFromWorker,
  startApp,
  viteUrls,
} from "../project.mjs";
import { seedsFile } from "../seeds.mjs";

/** The addresses registered with the sign-in providers use the first two */
const PORTS = { web: 4000, auth: 4001, billing: 4002, partner: 4003, inbox: 8725, smtp: 1725 };
const NODES = ["a", "b", "c"].map((name) => `${name}@localhost`);
/** Its own Erlang port mapper, so other Erlang programs here are never touched */
const EPMD_PORT = "44369";

const PANELS = app("", "lib", "typescript", "components", "E2EPanels.tsx");

/** Acme pays for a plan that covers its subaccounts */
const BILLING_SEEDS = `
# Plans, and a team subscription for Acme
Application.ensure_all_started(:sample_billing_db)
alias BillingWeb.Payments
alias BillingWeb.Payments.Subscription

plans = Payments.Seeds.seed_plans()

%Subscription{}
|> Subscription.changeset(%{
  billing_account_id: Payments.billing_account!(acme.id).id,
  plan_id: plans["Team Monthly"].id,
  user_id: account_admin.id,
  tenant_id: Payments.tenant(acme.id),
  provider: "fake",
  provider_subscription_id: "e2e_subscription",
  status: "active",
  current_period_start: now,
  current_period_end: DateTime.add(now, 30, :day)
})
|> Sample.BillingRepo.insert!()
`;

/**
 * The log stream only runs where KAFKA_PORT is set, which is in its own check: an app with a log
 * stream does not start when Kafka refuses it, and the other checks need the app. This is decided
 * at start, because Kafka support is only compiled for a project that has a log stream.
 */
const KAFKA_RUNTIME = `
# The end-to-end test's Kafka
case System.get_env("KAFKA_PORT") do
  nil ->
    config :imm_queue,
      queues_and_streams: [[id: "jobs", type: :queue, workers: [SampleAnnounceWorker]]]

  port ->
    config :imm_queue, kafka: [hosts: [localhost: String.to_integer(port)]]
end
`;

const setKafka = () =>
  edit(join(PROJECT_DIR, "config", "runtime.exs"), (content) => content + KAFKA_RUNTIME);

const addChat = () =>
  edit(PANELS, (content) =>
    swap(
      swap(
        content,
        '<main className="sections">',
        `<main className="sections">
    <section className="panel" data-testid="chat">
      <h2 className="panel-title">Chat</h2>
      <ChatChannel />
    </section>`,
      ),
      'import { Request } from "../requests";',
      'import { Request } from "../requests";\nimport ChatChannel from "./ChatChannel";',
    ),
  );

/** Its own Mailpit: the usual ports may belong to another project's inbox */
const keepEmailLocal = () => {
  edit(join(PROJECT_DIR, "config/dev/external_service_keys/email.exs"), (content) =>
    swap(content, /\n\s*api_key: "",/, ""),
  );
  edit(app("", "lib", "mix", "processes", "mailpit.ex"), (content) =>
    swap(
      swap(content, "@ui_port 8025", `@ui_port ${PORTS.inbox}`),
      "@smtp_port 1025",
      `@smtp_port ${PORTS.smtp}`,
    ),
  );
  edit(join(PROJECT_DIR, "config/dev/config.exs"), (content) =>
    swap(content, /:mailpit_url, "[^"]*"/, `:mailpit_url, "http://localhost:${PORTS.inbox}"`),
  );
};

/** Nothing is edited while the app runs, and looking for changes takes seconds on a busy computer */
const stopReloading = () =>
  edit(join(PROJECT_DIR, "config/dev/config.exs"), (content) =>
    swap(content, /code_reloader: true/g, "code_reloader: false"),
  );

const prepareLocal = () => {
  addPanelsToHome(["announcement", "report", "invoice"], ["jobs"]);
  addChat();
  addQueueRoute();
  ["announce", "record_event"].forEach(saveFromWorker);
  writeFileSync(SEEDS, seedsFile() + BILLING_SEEDS);
  keepEmailLocal();
  stopReloading();
  setKafka();
};

const localEnv = ({ port, infisical, docker, metricsPort }) => ({
  PORT: String(PORTS.web),
  AUTH_PORT: String(PORTS.auth),
  BILLING_PORT: String(PORTS.billing),
  PARTNER_PORT: String(PORTS.partner),
  DATABASE_PORT: String(port),
  CLUSTER_HOSTS: NODES.join(","),
  ERL_EPMD_PORT: EPMD_PORT,
  ...infisical,
  NO_BROWSER: "1",
  ...(docker ? { METRICS_DATABASE_PORT: String(metricsPort) } : {}),
});

const asNode = (name) => ["elixir", "--sname", name, "-S", "mix"];

/** The main UI and the store UI start in any order; each one's App file names it */
const uiUrl = async (serverLog, ui, tries = 60) => {
  const urls = viteUrls(serverLog),
    sources = await Promise.all(
      urls.map((url) =>
        fetch(new URL("src/App.tsx", url)).then(
          (response) => response.text(),
          () => "",
        ),
      ),
    ),
    url = urls[sources.findIndex((source) => source.includes(`${APP}_${ui}/App`))];
  if (url || !tries) return url;
  await sleep(1000);
  return uiUrl(serverLog, ui, tries - 1);
};

const startFirstNode = async (env) => {
  const { file, stopApp } = await startApp(env, [...asNode(NODES[0]), "phx.server"]);
  return { uiUrl: await uiUrl(file, "ui"), storeUrl: await uiUrl(file, "store_ui"), stopApp };
};

/** The running app holds the build lock, and everything is compiled by then */
const RUNNING = ["--no-compile", "--no-deps-check"];
const NO_LOCK = { MIX_OS_CONCURRENCY_LOCK: "0" };

/** The other nodes serve no pages: they join the cluster and run workers */
const startOtherNodes = (env) => {
  const children = NODES.slice(1).map((name) => {
    const [command, ...args] = [...asNode(name), "run", ...RUNNING, "--no-halt"],
      { child } = start(command, args, {
        cwd: PROJECT_DIR,
        env: { ...env, ...NO_LOCK },
        log: `node_${name[0]}`,
      });
    return child;
  });
  return () => children.forEach(stop);
};

const stopEpmd = () =>
  run("epmd", ["-kill"], { log: "epmd", env: { ERL_EPMD_PORT: EPMD_PORT } }).catch(() => null);

export { NO_LOCK, PORTS, prepareLocal, localEnv, startFirstNode, startOtherNodes, stopEpmd };
