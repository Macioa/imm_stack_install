package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/gen/initdocker"
)

const config = `import Config

# Components: run together with ` + "`mix phx.server`" + `, or released alone with ` + "`mix release <name>`" + `
config :imm_release_manager,
  components: [
    web: :my_app_web,
    ui: :my_app_ui,
    auth_db: {:my_app_auth_db, db: [:vector, :time_series]},
    mobile: {:my_app_mobile, mobile: [:android, :ios]}
  ]

config :imm_dep_manager,
  packages: [
    my_app: [
      {:jason, "~> 1.2"}
    ]
  ]
`

func fixture(t *testing.T) appdata.AppData {
	dir := t.TempDir()
	a := appdata.FromCamel("MyApp", dir, "sqlite")
	_ = os.MkdirAll(filepath.Join(a.AppDir, "my_app_ui"), 0o755)
	_ = os.WriteFile(filepath.Join(a.AppDir, "my_app_ui", "vite.config.ts"), nil, 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "config"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "config", "config.exs"), []byte(config), 0o644)
	return a
}

func TestGetComponents(t *testing.T) {
	cs := GetComponents(fixture(t))
	kinds := []string{}
	for _, c := range cs {
		kinds = append(kinds, c.Name+"="+c.Kind)
	}
	if got := strings.Join(kinds, ","); got != "web=elixir,ui=ui,auth_db=db,mobile=mobile" {
		t.Fatal(got)
	}
	if PgStage(cs[2].Aspects) != "pg_time_series_vector" {
		t.Fatal(PgStage(cs[2].Aspects))
	}
}

func TestWithComponent(t *testing.T) {
	out := WithComponent("api", "my_app_api", "")(config)
	if !strings.Contains(out, "mobile: [:android, :ios]}, api: :my_app_api]") {
		t.Fatal(out)
	}
	if WithComponent("web", "my_app_web", "")(config) != config {
		t.Fatal("web added twice")
	}
	one := "config :imm_release_manager, components: [web: :a_web, ui: :a_ui]\n"
	if got := WithComponent("x_db", "a_x_db", "{:a_x_db, db: []}")(one); got != "config :imm_release_manager, components: [web: :a_web, ui: :a_ui, x_db: {:a_x_db, db: []}]\n" {
		t.Fatal(got)
	}
}

const mix = `defmodule MyApp.MixProject do
  defp deps do
    [
      {:my_app, in_umbrella: true},
      # JSON
      {:jason, "~> 1.2"},
      {:req, "~> 0.5"},
      {:floki, ">= 0.30.0", only: :test}
    ]
  end
end
`

func TestMovePackages(t *testing.T) {
	moved := []appPackages{}
	out := movePackagesOut(mix, "my_app", &moved)
	want := "    [\n      {:my_app, in_umbrella: true},\n      {:floki, \">= 0.30.0\", only: :test},\n      " + depManager + "\n    ]"
	if !strings.Contains(out, want) {
		t.Fatal(out)
	}
	cfg := movePackagesIn(config, moved)
	if !strings.Contains(cfg, "  packages: [\n    my_app: [\n      {:jason, \"~> 1.2\"},\n      {:req, \"~> 0.5\"}\n    ]\n  ]") {
		t.Fatal(cfg)
	}
	// Running again moves nothing new
	again := []appPackages{}
	if movePackagesIn(cfg, again) != cfg {
		t.Fatal("not idempotent")
	}
}

func TestDockerfilesAndCompose(t *testing.T) {
	a := fixture(t)
	cs := GetComponents(a)
	for _, c := range cs {
		if !strings.HasPrefix(ComponentDockerfile(c), Syntax) {
			t.Fatal(c.Name)
		}
	}
	if !strings.Contains(ComponentDockerfile(cs[3]), "--secret id=keystore,env=MOBILE_ANDROID_KEYSTORE_BASE64 \\\n#     --secret id=keystore_password") {
		t.Fatal(ComponentDockerfile(cs[3]))
	}
	file, err := initdocker.GenDockerComposeIsolated(a, initdocker.Servable(components.GetComponents(a)))
	iso, _ := os.ReadFile(file)
	if err != nil || !strings.Contains(string(iso), "AUTH_DATABASE_HOST: \"my_app_auth_db\"") || !strings.Contains(string(iso), "UI_URL: \"http://localhost:4001\"") {
		t.Fatal(err, string(iso))
	}
}

func TestReleaseRun(t *testing.T) {
	a := fixture(t)
	res, err := Run(a, "prod", Opts{Platform: "android"})
	if err != nil || res.Error != "" || len(res.Files) != 1 {
		t.Fatal(err, res)
	}
	raw, _ := os.ReadFile(res.Files[0])
	if !strings.HasSuffix(res.Files[0], "prod__web-ui-auth_db.dockerfile") || !strings.Contains(string(raw), "# Targets: web, ui, auth_db") {
		t.Fatal(string(raw))
	}
	if strings.Count(string(raw), Syntax) != 1 {
		t.Fatal("syntax line repeated")
	}
	if res, _ := Run(a, "prod", Opts{Platform: "android"}); len(res.Files) != 0 {
		t.Fatal("overwrote a release")
	}
	if res, _ := Run(a, "prod", Opts{Names: []string{"web", "mobile"}, Platform: "android"}); !strings.Contains(res.Error, "released on its own") {
		t.Fatal(res.Error)
	}
	if res, _ := Run(a, "prod", Opts{Names: []string{"mobile"}, Platform: "ios"}); len(res.Notes) != 6 {
		t.Fatal(res.Notes)
	}
	for _, cloud := range Clouds {
		res, err := Run(a, cloud, Opts{Names: []string{"web", "auth_db"}, Cloud: cloud, Platform: "android"})
		if err != nil || len(res.Files) != 3 {
			t.Fatal(cloud, err, res)
		}
		tf, _ := os.ReadFile(res.Files[1])
		if strings.Contains(string(tf), "${") && !strings.Contains(string(tf), "${var.") {
			t.Fatal(cloud, string(tf))
		}
	}
}
