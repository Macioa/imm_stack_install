package components

import (
	"strings"
	"testing"
)

const cfg = "import Config\n\nconfig :imm_release_manager, components: [web: :my_web, db: {:my_db, db: []}]\n\nconfig :imm_dep_manager,\n  packages: [\n    my: [\n      {:jason, \"~> 1.2\"}\n    ]\n  ]\n"

func TestWithComponent(t *testing.T) {
	got := WithComponent("emails_queue", "my_emails_queue", "")(cfg)
	if !strings.Contains(got, "db: {:my_db, db: []}, emails_queue: :my_emails_queue]") {
		t.Fatal(got)
	}
	if WithComponent("emails_queue", "my_emails_queue", "")(got) != got {
		t.Fatal("not idempotent")
	}
	if !strings.Contains(WithComponent("events_db", "my_events_db", "{:my_events_db, db: [:vector]}")(cfg), "events_db: {:my_events_db, db: [:vector]}]") {
		t.Fatal("value")
	}
}

func TestComponentsList(t *testing.T) {
	m := entryRe.FindAllStringSubmatch(componentsList(cfg), -1)
	if len(m) != 2 || m[0][1] != "web" || m[1][3] != "my_db" {
		t.Fatal(m)
	}
}

func TestMoveOutIn(t *testing.T) {
	mix := "  defp deps do\n    [\n      # json\n      {:jason, \"~> 1.2\"},\n      {:my, in_umbrella: true},\n      {:req, \"~> 0.5\"}\n    ]\n  end\n"
	moved := []appPackages{}
	out := movePackagesOut(&moved, "my_web")(mix)
	want := "  defp deps do\n    [\n      {:my, in_umbrella: true},\n      " + ImmLibDep("imm_dep_manager") + "\n    ]\n  end\n"
	if out != want {
		t.Fatalf("%q", out)
	}
	conf := movePackagesIn(moved)(cfg)
	if !strings.Contains(conf, "    my_web: [\n      # json\n      {:jason, \"~> 1.2\"},\n      {:req, \"~> 0.5\"}\n    ]\n  ]") {
		t.Fatal(conf)
	}
	moved2 := []appPackages{{"my", []commentedDep{{nil, `{:jason, "~> 1.2"}`}, {nil, `{:imm_queue, github: "x"}`}}}}
	if c := movePackagesIn(moved2)(cfg); strings.Count(c, ":jason") != 1 || !strings.Contains(c, ":imm_queue") {
		t.Fatal(c)
	}
}

func TestEndpointPort(t *testing.T) {
	runtime := "config :my_app_auth, AuthWeb.Endpoint,\n  http: [port: String.to_integer(MyApp.Settings.get(\"AUTH_PORT\", \"4001\"))]\n" +
		"config :my_app_web, MyAppWeb.Endpoint, http: [port: String.to_integer(System.get_env(\"PORT\", \"4000\"))]\n"
	cases := map[string]int{"my_app_auth": 4001, "my_app_web": 4000, "my_app_worker": 0, "my_app": 0}
	for app, want := range cases {
		if got := endpointPort(runtime, app); got != want {
			t.Errorf("%s: got %d want %d", app, got, want)
		}
	}
}
