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
	if !strings.Contains(got, `test: ["ecto.create --quiet -r MyApp.EventsRepo", "ecto.migrate --quiet -r MyApp.EventsRepo", "test"]`) {
		t.Fatal(got)
	}
	if withTestRepo("MyApp.EventsRepo")(got) != got {
		t.Fatal("not idempotent")
	}
}

func TestRuntime(t *testing.T) {
	d := AppData(app, "events", nil)
	in := "import Config\n\nif config_env() == :prod do\nend\n"
	got := withRuntimeLine(d)(withRuntimeHelper(in))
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
