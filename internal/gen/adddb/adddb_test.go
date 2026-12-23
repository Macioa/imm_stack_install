package adddb

import (
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
)

var app = appdata.AppData{AppNameSnake: "my_app", AppNameCamel: "MyApp", AppDir: "apps", Database: "postgres"}

func TestTestRepo(t *testing.T) {
	in := "  defp aliases do\n    [\n      setup: [\"deps.get\"]\n    ]"
	got := withTestRepo("MyApp.EventsRepo")(in)
	if !strings.Contains(got, `"test.db": [fn _ -> System.put_env("IMM_TEST_DB", "true") end, "ecto.create --quiet -r MyApp.EventsRepo", "ecto.migrate --quiet -r MyApp.EventsRepo", "test --include db"]`) {
		t.Fatal(got)
	}
	if withTestRepo("MyApp.EventsRepo")(got) != got {
		t.Fatal("not idempotent")
	}
}

func TestRuntime(t *testing.T) {
	d := AppData(app, "events", nil)
	in := "import Config\n\nif config_env() == :prod do\nend\n"
	got := withRuntimeLine(d)(withRuntimeHelper(d)(in))
	if !strings.Contains(got, "\nend\nif Code.ensure_loaded?(MyApp.EventsRepo), do: config(:my_app_events_db, MyApp.EventsRepo, db.(\"EVENTS\"))\n\nif config_env() == :prod") {
		t.Fatal(got)
	}
}

func TestConnectionGroup(t *testing.T) {
	d := AppData(app, "events", nil)
	file := connectionsFile("my_app", "dev", "databases", "Database", []keyGroup{sharedDatabaseGroup})
	got := withDatabaseGroups(d)(file)
	if !strings.HasSuffix(got, "      url: \"\"\n    ]\n  ]\n") || !strings.Contains(got, "    events_database: [\n      host: \"\",") || strings.Count(got, "    database: [") != 1 {
		t.Fatal(got)
	}
}

func TestAspectsAndRender(t *testing.T) {
	if checkAspects(appdata.AppData{Database: "sqlite"}, []string{"vector"}) == nil || checkAspects(app, []string{"nope"}) == nil {
		t.Fatal("aspect checks")
	}
	d := AppData(app, "main", []string{"vector"})
	if !d.Main || d.Repo != "MyApp.Repo" {
		t.Fatal(d.Names)
	}
	if !strings.Contains(render("repo", map[string]string{"Repo": "R", "OtpApp": "o", "adapter": "A", "scrivener": "\n  use Scrivener\n"}), "adapter: A\n\n  use Scrivener\nend\n") {
		t.Fatal("repo")
	}
}

func TestMainDbTestHelpers(t *testing.T) {
	helper := withSandbox("MyApp.Repo")("ExUnit.start()\n")
	if helper != "ExUnit.start()\n\nif :db in ExUnit.configuration()[:include] do\n  Ecto.Adapters.SQL.Sandbox.mode(MyApp.Repo, :manual)\nend\n" || withSandbox("MyApp.Repo")(helper) != helper {
		t.Fatalf("%q", helper)
	}
	conn := withConnCaseDb("MyApp")("  using do\n    quote do\n      import Plug.Conn\n    end\n  end\n\n  setup _tags do\n    {:ok, conn: 1}\n")
	if !strings.Contains(conn, "  using opts do\n    db = Keyword.get(opts, :db, true)\n\n    quote do\n      if unquote(db), do: @moduletag(:db)\n\n      import Plug.Conn") ||
		!strings.Contains(conn, "setup tags do\n    if tags[:db], do: MyApp.DataCase.setup_sandbox(tags)\n") {
		t.Fatal(conn)
	}
	if got := withErrorJsonNoDb("  use MyAppWeb.ConnCase, async: true\n"); got != "  use MyAppWeb.ConnCase, async: true, db: false\n" {
		t.Fatal(got)
	}
	if got := withTestDbEnv("preferred_envs: [precommit: :test]"); got != `preferred_envs: ["test.db": :test, precommit: :test]` || withTestDbEnv(got) != got {
		t.Fatal(got)
	}
}

func TestRuntimeHelperReadsSettings(t *testing.T) {
	d := AppData(app, "events", nil)
	got := withRuntimeHelper(d)("import Config\n\nif config_env() == :prod do\nend\n")
	if !strings.Contains(got, "    ],\n    MyApp.Settings.all()\n  )\nend\n\nif config_env() == :prod do\n") || strings.Contains(got, "connection_env") {
		t.Fatal(got)
	}
}

// The repo metrics go before the VM metrics, with or without phx.new's comment above them.
func TestRepoMetrics(t *testing.T) {
	for _, vm := range []string{"      # VM Metrics\n      summary(\"vm.memory.total\", unit: {:byte, :kilobyte}),", "      summary(\"vm.memory.total\", unit: {:byte, :kilobyte}),"} {
		in := "    [\n      summary(\"phoenix.x\"),\n\n" + vm + "\n    ]\n"
		got := withRepoMetrics("my_app")(in)
		if !strings.Contains(got, "summary(\"phoenix.x\"),\n\n      summary(\"my_app.repo.query.total_time\",") || !strings.Contains(got, "\n\n"+vm) || strings.Contains(got, "# Database Metrics") {
			t.Fatal(got)
		}
		if withRepoMetrics("my_app")(got) != got {
			t.Fatal("not idempotent")
		}
	}
}

func TestAdapterTemplates(t *testing.T) {
	doc := facade("my_app", "MyApp", "TimeSeries", render("time_series_doc", nil), render("time_series_examples", map[string]string{"AppNameCamel": "MyApp"}),
		render("time_series_callbacks", nil), render("time_series_calls", nil))
	for _, want := range []string{
		"  Another store needs only another module with these callbacks.\n\n  ## Examples\n\n      alias MyApp.TimeSeries\n      TimeSeries.insert_all(\"readings\",",
		"  @doc ~s[Counts and averages per interval (\"1 hour\", \"15 minutes\") from `from` up to `to`.]\n",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("facade misses %q:\n%s", want, doc)
		}
	}
	pg := render("vector_postgres", map[string]string{"AppNameCamel": "MyApp", "AppNameSnake": "my_app", "IDENT": render("ident", nil)})
	if !strings.Contains(pg, "      config :my_app, MyApp.Vector, adapter: MyApp.Vector.Postgres, repo: MyApp.SearchRepo\n") || strings.Contains(pg, "# Table names go into the SQL") {
		t.Error(pg)
	}
	if got := render("seeds", map[string]string{"PrivDir": "priv/events_repo"}); got != "# Script for populating the database. Run it with:\n#\n#     mix run priv/events_repo/seeds.exs\n" {
		t.Errorf("%q", got)
	}
	if errors := render("ecto_errors", nil); !strings.HasPrefix(errors, "## From Ecto.Changeset.cast/4\nmsgid \"can't be blank\"\nmsgstr \"\"\n") {
		t.Error(errors[:80])
	}
}
