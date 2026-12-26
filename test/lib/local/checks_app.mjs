/**
 * Checks of the running app: Postgres, vector and time series databases, the extra API and UI,
 * the chat channel, queues across a cluster, Kafka, and the mobile app's web build.
 *
 * @module test/lib/local/checks_app
 * @example
 * ```js
 * import { APP_CHECKS } from "./checks_app.mjs";
 * ```
 */
import { createReadStream, existsSync, statSync } from "node:fs";
import { createServer } from "node:http";
import { extname, join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";
import { signIn } from "../browser.mjs";
import { create, expectEqual, expectMissing, panel, row, show, workIn } from "../checks.mjs";
import { isWindows, run } from "../exec.mjs";
import { PROJECT_DIR } from "../paths.mjs";
import { app } from "../project.mjs";
import { PASSWORD, PEOPLE } from "../seeds.mjs";
import { freePort } from "../setup.mjs";
import { runInContainer } from "./container.mjs";
import { evidence } from "./evidence.mjs";
import { startOtherNodes } from "./project.mjs";
import { REPOS, runScript } from "./scripts.mjs";

const needsDocker = ({ docker }) => (docker ? null : "Docker is not running");

const databaseChecks = [
  {
    area: "Databases",
    name: "Postgres: every database is its own",
    blank: true,
    run: async ({ page, env }) => {
      const found = await runScript("databases", env),
        names = Object.keys(REPOS).map((name) => found[name]);
      expectEqual(new Set(names).size, names.length, "Separate databases");
      await evidence(page, "Databases on Postgres", Object.entries(found));
    },
  },
  {
    area: "Databases",
    name: "Postgres: an account sees and adds its own rows",
    run: async ({ page }) => {
      await signIn(page, PEOPLE.accountAdmin);
      await workIn(page, "Acme");
      await create(page, "invoice", { customer: "Added on Postgres", amount: 42 });
      await row(page, "invoice", "Acme customer").waitFor();
      await expectMissing(page, "invoice", "Globex customer");
    },
  },
  {
    area: "Databases",
    name: "Vector: finds the closest match",
    blank: true,
    run: async ({ page, env }) => {
      const { order = "" } = await runScript("vector", env);
      expectEqual(order.replace(/ \([\d.]+\)/g, ""), "apple, pear, truck", "Closest first");
      await evidence(page, "Vector search", [
        ["Looking for", "something like an apple"],
        ["Closest first (distance)", order],
      ]);
    },
  },
  {
    area: "Databases",
    name: "Time series: TimescaleDB groups readings by day",
    blank: true,
    needs: needsDocker,
    run: async ({ page, env }) => {
      const { days, version } = await runScript("time_series", env);
      expectEqual(days, "24, 24", "Readings per day");
      await evidence(page, "Time series", [
        ["TimescaleDB", version],
        ["Hourly readings stored", "48, over two days"],
        ["Readings per day", days],
      ]);
    },
  },
];

const say = async (page, text) => {
  const chat = panel(page, "chat");
  await chat.getByPlaceholder("Say something to the chat").fill(text);
  await chat.getByRole("button", { name: "Send" }).click();
};

const commandChecks = [
  {
    area: "APIs, UIs and channels",
    name: "add_api: the partner API runs on its own port",
    blank: true,
    run: async ({ page, partner }) => {
      const response = await page.request.get(`${partner}/nodes`),
        { current_node } = await response.json();
      await evidence(page, "The partner API", [
        ["Address", partner],
        ["Answers as", current_node],
      ]);
    },
  },
  {
    area: "APIs, UIs and channels",
    name: "add_ui: the store UI opens and signs in",
    blank: true,
    run: async ({ page, storeUrl }) => {
      if (!storeUrl) throw new Error("The store UI did not start");
      await page.goto(storeUrl);
      await page.getByTestId("announcement").waitFor();
      await signIn(page, PEOPLE.member);
    },
  },
  {
    area: "APIs, UIs and channels",
    name: "gen_channel: a message reaches another person right away",
    run: async ({ page, newPage }) => {
      const other = await newPage({});
      await signIn(page, PEOPLE.member);
      await signIn(other, PEOPLE.outsider);
      await panel(page, "chat").getByText("Chat channel joined").waitFor();
      await panel(other, "chat").getByText("Chat channel joined").waitFor();
      await say(other, "Hello from someone else");
      await panel(page, "chat").getByText("Hello from someone else").waitFor();
      await other.context().close();
      await show(panel(page, "chat"));
    },
  },
];

const nodesOf = (api) =>
  fetch(`${api}/nodes`)
    .then((response) => response.json())
    .catch(() => ({ total_nodes: 0 }));

const connected = async (api, want, deadline = Date.now() + 4 * 60_000) => {
  const nodes = await nodesOf(api);
  if (nodes.total_nodes === want) return nodes;
  if (Date.now() > deadline) throw new Error(`Only ${nodes.total_nodes} of ${want} servers joined`);
  await sleep(1000);
  return connected(api, want, deadline);
};

const JOBS = 5;

const isJobSent = (response) => response.url().includes("/e2e/queue/jobs");

const sendJobs = async (page, left = JOBS) => {
  if (!left) return;
  await Promise.all([
    page.waitForResponse(isJobSent),
    panel(page, "queues").getByRole("button", { name: "Send to jobs" }).click(),
  ]);
  await sendJobs(page, left - 1);
};

/** Every page of the list, so a job that ran twice can't hide on the next one */
const savedBy = (page, api, queue) =>
  page.evaluate(
    async ([url, title]) => {
      const response = await fetch(url, { credentials: "include" }),
        { data } = await response.json();
      return data.filter((item) => item.title === title).length;
    },
    [`${api}/api/announcement?page_size=100`, `Made by the ${queue} worker`],
  );

/** The wait gives a second run of the same job time to show up */
const checkCluster = async (page, api) => {
  const { current_node, connected_nodes } = await connected(api, 3);
  await sendJobs(page);
  await row(page, "announcement", "Made by the jobs worker").waitFor();
  await sleep(5000);
  expectEqual(await savedBy(page, api, "jobs"), JOBS, "Jobs run");
  await evidence(page, "Three servers, one queue", [
    ["Servers", [current_node, ...connected_nodes].join(", ")],
    ["Jobs sent", JOBS],
    ["Jobs run", JOBS],
  ]);
};

/** In a window opened only now: a first image build takes minutes and most of the memory */
const seeEventRow = async (newPage) => {
  const page = await newPage();
  await signIn(page, PEOPLE.member);
  await row(page, "announcement", "Made by the events worker").waitFor();
  await show(panel(page, "announcement"));
  return page;
};

const queueChecks = [
  {
    area: "Queues across servers",
    name: "Cluster: three servers join, and each job runs once",
    run: async ({ page, api, env }) => {
      const _user = await signIn(page, PEOPLE.member),
        stopNodes = startOtherNodes(env);
      await checkCluster(page, api).finally(stopNodes);
    },
  },
  {
    area: "Queues across servers",
    name: "Kafka: a log stream message reaches its worker",
    needs: needsDocker,
    blank: true,
    run: async ({ newPage, env, kafkaPort }) => {
      const kafkaEnv = { ...env, KAFKA_PORT: String(kafkaPort) },
        options = isWindows ? { execute: runInContainer } : {},
        { started, saved } = await runScript("kafka", kafkaEnv, options);
      expectEqual(started, "true", "The app starts with a log stream (logs/script_kafka.log)");
      expectEqual(saved, "true", "The worker got the message");
      return seeEventRow(newPage);
    },
  },
];

const TYPES = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css" };

/** A folder of built files on 8081 or the next free port, the ones Expo's dev server uses */
const serveFolder = async (dir) => {
  const port = await freePort(8081),
    server = createServer(({ url }, response) => {
      const { pathname } = new URL(url, "http://localhost"),
        wanted = join(dir, decodeURIComponent(pathname)),
        file = existsSync(wanted) && statSync(wanted).isFile() ? wanted : join(dir, "index.html");
      response.setHeader("content-type", TYPES[extname(file)] || "application/octet-stream");
      createReadStream(file).pipe(response);
    });
  await new Promise((resolve) => server.listen(port, resolve));
  return { url: `http://localhost:${port}`, close: () => server.close() };
};

const openBuild = async (page, dir) => {
  const { url, close } = await serveFolder(dir);
  try {
    await page.goto(url);
    await page.getByPlaceholder("Email").fill(PEOPLE.member);
    await page.getByPlaceholder("Password").fill(PASSWORD);
    await page.getByText("Sign in", { exact: true }).click();
    await page.getByText(`Signed in as ${PEOPLE.member}`).waitFor();
  } finally {
    close();
  }
};

const mobileCheck = {
  area: "Mobile",
  name: "add_mobile: its web build opens and signs in",
  blank: true,
  run: async ({ page, api, auth }) => {
    const cwd = join(PROJECT_DIR, "apps"),
      env = {
        EXPO_PUBLIC_API_URL: `${api}/api/`,
        EXPO_PUBLIC_SOCKET_URL: `${api.replace("http", "ws")}/socket`,
        EXPO_PUBLIC_AUTH_URL: `${auth}/`,
        EXPO_NO_TELEMETRY: "1",
        CI: "1",
      };
    await run("pnpm", ["typecheck:mobile"], { cwd, env, log: "mobile_typecheck" });
    await run("pnpm", ["export:mobile"], { cwd, env, log: "mobile_export" });
    await openBuild(page, app("mobile", "dist"));
  },
};

const APP_CHECKS = [...databaseChecks, ...commandChecks, ...queueChecks, mobileCheck];

export { APP_CHECKS, needsDocker };
