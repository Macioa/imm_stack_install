#!/usr/bin/env node
/**
 * Makes a sample project with the imm_stack_install commands, runs it, and checks it in a browser.
 * Results go to test/output: report.html, screenshots and logs. Nothing outside test/ changes.
 * Needs Node 22 or newer, Go, git, Postgres and an internet connection; the bundle brings Elixir
 * and Erlang.
 *
 * Usage: node test/run.mjs [--reuse]
 * --reuse checks the sample made by the last run instead of making a new one; the report then
 * shows that run's command times and its check without auth.
 *
 * @module test/run
 * @example
 * ```sh
 * node test/run.mjs
 * ```
 */
import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { LOGS_DIR, WORK_DIR } from "./lib/paths.mjs";
import {
  cleanOutput,
  freePort,
  installPackages,
  say,
  sayCheck,
  sayCommand,
  timedStep,
} from "./lib/setup.mjs";

const REUSE = process.argv.includes("--reuse");
const SAVED_FILE = join(WORK_DIR, "last_run.json");
const FIRST_PORT = 4700;

const findPorts = async () => {
  const web = await freePort(FIRST_PORT),
    auth = await freePort(web + 1),
    oauth = await freePort(auth + 1);
  return { web, auth, oauth };
};

const loadModules = async () => {
  const names = [
      ...["bundle", "tool", "commands", "postgres", "project"],
      ...["oauth", "browser", "checks", "report"],
    ],
    loaded = await Promise.all(names.map((name) => import(`./lib/${name}.mjs`)));
  return Object.fromEntries(names.map((name, index) => [name, loaded[index]]));
};

/** Starts the app, runs a stage's checks in the browser and stops the app again */
const checkStage = async (stage, { modules, step, checks, ports, env }) => {
  const { project, browser, checks: suite } = modules,
    { uiUrl, stopApp } = await step("Start the app", () => project.startApp(env)),
    { newPage, close } = await browser.openBrowser(uiUrl).catch((error) => {
      stopApp();
      throw error;
    }),
    onCheck = (result) => {
      checks.push(result);
      sayCheck(result);
    };
  return suite
    .runChecks(stage, {
      newPage,
      api: `http://localhost:${ports.web}`,
      auth: `http://localhost:${ports.auth}`,
      onCheck,
    })
    .finally(() => Promise.all([close(), stopApp()]));
};

const runCommands = (stage, name, { modules, step, commands }) =>
  step(name, () =>
    modules.commands.runStage(stage, {
      onStep: (result) => {
        commands.push(result);
        sayCommand(result);
      },
    }),
  );

/** First stage: the project has no sign-in yet, so the entity without auth is open to anyone */
const makeSample = async (context) => {
  const { modules, step, commands, checks, ports, database } = context,
    { bundle, tool, project } = modules,
    env = { PORT: ports.web, ...database };
  await step("Build imm_stack_install", tool.buildTool);
  await step("Install the dependency bundle", bundle.installBundle);
  await runCommands("public", "Make the project and the entity without auth", context);
  project.preparePublicPage();
  await step("Compile and migrate", () => project.setupDatabase(env, { seed: false }));
  await checkStage("public", { ...context, env });
  await modules.commands.discardEdits();
  await runCommands("auth", "Add auth, queues, workers and the other entities", context);
  writeFileSync(SAVED_FILE, JSON.stringify({ commands, checks }));
};

/** Second stage: accounts, OAuth, access and queues */
const checkSample = async (context) => {
  const { modules, step, ports, database } = context,
    { commands, project, oauth } = modules,
    env = { PORT: ports.web, AUTH_PORT: ports.auth, ...database, ...oauth.oauthKeys() },
    providers = await oauth.startOAuth(ports.oauth);
  await commands.discardEdits();
  project.prepareProject({ oauthPort: ports.oauth });
  await step("Compile, migrate and seed", () => project.setupDatabase(env));
  return checkStage("auth", { ...context, env }).finally(providers.close);
};

/** Runs an action beside a Postgres of its own, which is stopped again whatever happens */
const withDatabase = async ({ startPostgres }, step, action) => {
  const { port, stop } = await step("Start Postgres", startPostgres);
  return action({ DATABASE_PORT: String(port) }).finally(stop);
};

const runAll = async (context) => {
  const { step, modules } = context,
    { browser, postgres } = modules;
  await step("Install the test browser", browser.installBrowser);
  return withDatabase(postgres, step, async (database) => {
    if (!REUSE) await makeSample({ ...context, database });
    await checkSample({ ...context, database });
    return true;
  });
};

const main = async () => {
  cleanOutput({ keep: REUSE });
  installPackages();
  const setup = [],
    { commands, checks } = REUSE
      ? JSON.parse(readFileSync(SAVED_FILE, "utf8"))
      : { commands: [], checks: [] },
    modules = await loadModules(),
    context = { modules, commands, checks, step: timedStep(setup), ports: await findPorts() },
    finished = await runAll(context).catch((error) => say(`\nStopped: ${error.message}`)),
    { file, passed, count } = modules.report.writeReport({
      setup,
      commands,
      checks,
      expected: modules.checks.CHECKS,
      finished: !!finished,
    });
  writeFileSync(join(LOGS_DIR, "checks.json"), JSON.stringify(checks, null, 2));
  say(`\n${passed} of ${count} checks passed\nReport: ${file}`);
  process.exit(finished && passed === count ? 0 : 1);
};

main();
