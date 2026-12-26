/**
 * Small Elixir scripts run inside the sample, for what a browser can't see. They print lines like
 * "E2E name=value", which come back as an object. No script prints a key.
 *
 * @module test/lib/local/scripts
 * @example
 * ```js
 * import { runScript } from "./scripts.mjs";
 * const { nearest } = await runScript("vector", env);
 * ```
 */
import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { mix } from "../project.mjs";
import { PAYMENT_SCRIPTS } from "./payment_scripts.mjs";
import { NO_LOCK } from "./project.mjs";
import { WORK_DIR } from "../paths.mjs";

const REPOS = { main: "Repo", auth: "AuthRepo", billing: "BillingRepo", search: "SearchRepo" };

const say = `say = fn name, value -> IO.puts("E2E #{name}=#{value}") end`;

/** A made-up code is refused either way; the refusal says whether the keys themselves are good */
const KEYS = `Application.ensure_all_started(:req)
alias AuthWeb.OAuth.Adapter
alias Sample.Settings

answer = fn
  {:ok, %{"error" => error}} when is_binary(error) -> error
  {:error, {:http_error, _status, %{"error" => error}}} when is_binary(error) -> error
  {:error, {:http_error, status, _body}} -> "http #{status}"
  _other -> "no answer"
end

for spec <- Adapter.enabled_providers() do
  redirect = "http://localhost:#{System.fetch_env!("AUTH_PORT")}/oauth/#{spec.name}/callback"
  say.(spec.name, answer.(Adapter.exchange_code(spec, "not-a-real-code", "e2e", redirect)))
end

stripe = Settings.get("STRIPE_SECRET_KEY")
paypal = Settings.get("PAYPAL_SECRET") && Settings.get("PAYPAL_CLIENT_ID")

say.("stripe", cond do
  is_nil(stripe) -> "missing"
  stripe =~ "_live_" -> "live"
  true -> "test"
end)

say.("paypal", cond do
  is_nil(paypal) -> "missing"
  Settings.get("PAYPAL_LIVE") == "true" -> "live"
  true -> "test"
end)
`;

const DATABASES = `for {name, repo} <- [${Object.entries(REPOS)
  .map(([name, repo]) => `{"${name}", Sample.${repo}}`)
  .join(", ")}] do
  %{rows: [[database, version]]} = repo.query!("select current_database(), current_setting('server_version')")
  say.(name, "#{database} on Postgres #{version}")
end
`;

const VECTOR = `alias Sample.SearchRepo
SearchRepo.query!("create table if not exists e2e_items (name text, embedding vector(3))")
SearchRepo.query!("truncate e2e_items")
SearchRepo.query!("insert into e2e_items values ('apple', '[1,0.1,0]'), ('pear', '[0.8,0.4,0]'), ('truck', '[0,0,1]')")

%{rows: rows} =
  SearchRepo.query!("select name, round((embedding <-> '[1,0,0]')::numeric, 2)::text from e2e_items order by embedding <-> '[1,0,0]'")

say.("order", Enum.map_join(rows, ", ", fn [name, distance] -> "#{name} (#{distance})" end))
`;

const TIME_SERIES = `alias Sample.MetricsRepo
MetricsRepo.query!("drop table if exists e2e_readings")
MetricsRepo.query!("create table e2e_readings (time timestamptz not null, value float)")
MetricsRepo.query!("select create_hypertable('e2e_readings', 'time')")

MetricsRepo.query!("insert into e2e_readings select t, 1 from generate_series('2026-01-01'::timestamptz, '2026-01-02 23:00'::timestamptz, '1 hour') t")

%{rows: rows} =
  MetricsRepo.query!("select sum(value)::int from (select time_bucket('1 day', time, 'UTC') as day, value from e2e_readings) d group by day order by day")

%{rows: [[version]]} = MetricsRepo.query!("select extversion from pg_extension where extname = 'timescaledb'")
say.("days", rows |> List.flatten() |> Enum.join(", "))
say.("version", version)
`;

/** Starts the sample with its log stream on, sends one message and waits for the worker's row */
const KAFKA = `case Application.ensure_all_started(:sample) do
  {:ok, _apps} ->
    say.("started", true)
    title = "Made by the events worker"
    ImmQueue.send("events", %{payload: %{"title" => title}})

    saved? = fn _try ->
      Process.sleep(1000)
      %{rows: [[count]]} = Sample.Repo.query!("select count(*) from announcements where title = $1", [title])
      count > 0
    end

    say.("saved", Enum.any?(1..30, saved?))

  {:error, reason} ->
    IO.inspect(reason)
    say.("started", false)
end
`;

/** A made-up setting that is nowhere but in the local Infisical */
const INFISICAL = `say.("setting", Sample.Settings.get("E2E_SETTING"))`;

const SCRIPTS = {
  infisical: INFISICAL,
  keys: KEYS,
  databases: DATABASES,
  vector: VECTOR,
  time_series: TIME_SERIES,
  kafka: KAFKA,
  ...PAYMENT_SCRIPTS,
};

const START = `Enum.each([:sample_db, :sample_auth_db, :sample_billing_db, :sample_search_db, :sample_metrics_db], &Application.ensure_all_started/1)`;

const answers = (file) =>
  Object.fromEntries(
    [...readFileSync(file, "utf8").matchAll(/^E2E (\w+)=(.*?)\r?$/gm)].map(([, name, value]) => [
      name,
      value,
    ]),
  );

const runHere = (script, log, env) =>
  mix(["run", "--no-compile", "--no-deps-check", "--no-start", script], log, env);

const runScript = async (name, env, { execute = runHere } = {}) => {
  const script = join(WORK_DIR, `${name}.exs`),
    head = name === "keys" ? "" : `${START}\n`,
    _written = writeFileSync(script, `${head}${say}\n${SCRIPTS[name]}`),
    { file } = await execute(script, `script_${name}`, { ...env, ...NO_LOCK });
  return answers(file);
};

export { runScript, REPOS };
