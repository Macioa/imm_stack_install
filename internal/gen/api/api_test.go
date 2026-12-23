package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
)

// Every template renders: a ${} without a value panics.
func TestTemplatesRender(t *testing.T) {
	a := ApiAppData{AppData: appdata.FromCamel("MyApp", t.TempDir(), "sqlite"), ApiNameSnake: "admin", ApiNameCamel: "AdminWeb", ApiPort: 4001, ApiPortEnv: "ADMIN_PORT"}
	for _, f := range files(a) {
		if f.tmpl != "" {
			_ = render(f.tmpl, vars(a))
		}
	}
	if !strings.Contains(render("mix_exs", vars(a)), "ecto.create --quiet -r MyApp.Repo") {
		t.Fatal("mix_exs test alias")
	}
	if !strings.Contains(render("fallback_controller", vars(a)), "put_view(json: AdminWeb.ErrorJSON)") {
		t.Fatal("fallback views")
	}
}

func testApi(dir string) ApiAppData {
	return ApiAppData{AppData: appdata.FromCamel("MyApp", dir, "sqlite"), ApiNameSnake: "admin", ApiNameCamel: "AdminWeb", ApiPort: 4001, ApiPortEnv: "ADMIN_PORT"}
}

// testdata/ts_templates.golden holds what the TS templates render for my_app / admin, in this order:
// apiRuntimeConfig (inject_api_to_runtime_config.ts), swaggerRoutes (inject_swagger_route.ts), and
// security, then authScheme + webAuthUrl (inject_swagger_auth.ts).
func TestTemplatesMatchTS(t *testing.T) {
	raw, err := os.ReadFile("testdata/ts_templates.golden")
	if err != nil {
		t.Fatal(err)
	}
	a := testApi(t.TempDir())
	want := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n=====\n")
	got := []string{
		apiRuntimeConfig(a),
		swaggerRoutes(a, ApiSwagger(a)),
		swaggerSecurity,
		authScheme("auth_url()", "Signs in through the auth app and sends its access token as a Bearer header.") + webAuthUrl(a.AppData),
	}
	if len(want) != len(got) {
		t.Fatalf("golden has %d templates, want %d", len(want), len(got))
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("template %d:\n got %q\nwant %q", i, got[i], want[i])
		}
	}
}

func TestNewTemplateText(t *testing.T) {
	a := testApi(t.TempDir())
	for name, want := range map[string]string{
		"endpoint":            "  plug(MyApp.Plugs.ClientIp)\n  plug(MyApp.Plugs.SecurityHeaders)\n\n  plug(Plug.Static,",
		"error_json":          "do: template |> Phoenix.Controller.status_message_from_template() |> ErrorBody.detail()",
		"fallback_controller": "|> json(ErrorBody.changeset(changeset))",
		"page_controller":     "defp health, do: %{name: \"my_app_admin\", status: \"ok\"}",
		"status_controller":   "  @spec status() :: status_response()\n  defp status do",
		"conn_case":           "defmodule AdminWeb.ConnCase do\n  @moduledoc \"\"\"\n  The test case for the API app's requests",
	} {
		if got := render(name, vars(a)); !strings.Contains(got, want) {
			t.Errorf("%s misses %q:\n%s", name, want, got)
		}
	}
	if got := render("api_spec", map[string]string{"spec": "AdminWeb.ApiSpec"}); !strings.Contains(got, "What `ImmSpecNSwag.Spec` merges over this app's spec") {
		t.Error(got)
	}
}

// The API's block follows the web endpoint's server switch, in its old and its Settings form, once.
func TestInjectRuntimeConfig(t *testing.T) {
	for _, when := range []string{`System.get_env("PHX_SERVER")`, `MyApp.Settings.get("PHX_SERVER") || MyApp.Settings.prod?()`} {
		a := testApi(t.TempDir())
		file := filepath.Join(a.UmbrellaDir, "config", "runtime.exs")
		_ = os.MkdirAll(filepath.Dir(file), 0o755)
		before := "import Config\n\nif " + when + " do\n  config :my_app_web, MyAppWeb.Endpoint, server: true\nend\n\nif config_env() == :prod do\nend\n"
		_ = os.WriteFile(file, []byte(before), 0o644)
		if _, err := injectRuntimeConfig(a); err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(file)
		want := strings.Replace(before, "server: true\nend\n", "server: true\nend\n"+apiRuntimeConfig(a), 1)
		if string(raw) != want {
			t.Fatalf("got %q\nwant %q", raw, want)
		}
		if _, err := injectRuntimeConfig(a); err != nil {
			t.Fatal(err)
		}
		if again, _ := os.ReadFile(file); string(again) != want {
			t.Fatal("second run changed runtime.exs")
		}
	}
}

func TestSignsIn(t *testing.T) {
	a := testApi(t.TempDir())
	if signsIn(a) {
		t.Fatal("no auth app yet")
	}
	_ = os.MkdirAll(a.AuthAppDir, 0o755)
	if !signsIn(a) {
		t.Fatal("an API added after auth signs in through it")
	}
	a.ApiNameSnake = "auth"
	if signsIn(a) {
		t.Fatal("the auth app gets its own scheme from add_auth")
	}
}

func TestInjectApiAuthScheme(t *testing.T) {
	a := testApi(t.TempDir())
	sw := ApiSwagger(a)
	if file, err := InjectApiAuthScheme(a.AppData, sw); err != nil || file != "" {
		t.Fatalf("a missing ApiSpec is left alone: %q %v", file, err)
	}
	if _, err := GenApiSpec(a, sw); err != nil {
		t.Fatal(err)
	}
	spec := filepath.Join(sw.LibDir, "api_spec.ex")
	if _, err := InjectApiAuthScheme(a.AppData, sw); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(spec)
	got := string(raw)
	for _, want := range []string{
		"      servers: [%{url: \"/\"}],\n      components: %{securitySchemes: %{\"auth\" => auth_scheme()}},\n      security: [%{\"auth\" => []}]\n    }\n  end\n\n  defp auth_scheme do\n    auth_url = auth_url()\n",
		"    MyApp.Settings.get(\"AUTH_URL\") || Application.get_env(:my_app, :ui, [])[:AUTH_URL] ||\n      \"http://localhost:#{MyApp.Settings.get(\"AUTH_PORT\", \"4001\")}\"\n  end\nend\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if _, err := InjectApiAuthScheme(a.AppData, sw); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.ReadFile(spec); string(again) != got {
		t.Fatal("second run changed the spec")
	}
}
