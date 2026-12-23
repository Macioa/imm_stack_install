package auth

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/gen/api"
)

const runtimeExs = "import Config\n\nMyApp.Settings.load!(config_env(), __DIR__)\n\nif config_env() == :prod do\n  :ok\nend\n"

func runtimeApp(t *testing.T) (api.ApiAppData, string) {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "config", "runtime.exs")
	write(t, file, runtimeExs)
	return api.ApiAppData{
		AppData:      appdata.AppData{UmbrellaDir: dir, AppDir: filepath.Join(dir, "apps"), AppNameSnake: "my_app", AppNameCamel: "MyApp", AuthAppAtom: ":my_app_auth"},
		ApiNameSnake: "auth", ApiNameCamel: "AuthWeb",
	}, file
}

// The token seed, email and security blocks read <App>.Settings: the first two right after the
// settings load, SecurityEnv before phx.new's prod block. Each is added once.
func TestRuntimeBlocksReadSettings(t *testing.T) {
	a, file := runtimeApp(t)
	apply := func() {
		t.Helper()
		if _, err := runtimeApiToken(a); err != nil {
			t.Fatal(err)
		}
		if _, err := runtimeEmail(a); err != nil {
			t.Fatal(err)
		}
		if err := securityRuntime(a.AppData); err != nil {
			t.Fatal(err)
		}
	}
	apply()
	got := read(t, file)
	wants := []string{
		"MyApp.Settings.load!(config_env(), __DIR__)\n\n# Email (external_service_keys/email.exs): an API key switches the mailer to\n",
		"email = &MyApp.Settings.get(\"EMAIL_#{&1}\")\n",
		"        for({key, name} <- [api_key: \"API_KEY\", domain: \"DOMAIN\"], value = email.(name), do: {key, value})\n",
		"  from: {email.(\"FROM_NAME\") || \"MyApp\", email.(\"FROM_ADDRESS\") || \"contact@example.com\"}\n\n# API access tokens (external_service_keys/api_token.exs): prod needs its own signing seed\napi_token_seed =\n  MyApp.Settings.get(\"API_TOKEN_SIGNING_SEED\") ||\n",
		"    MyApp.Settings.fetch!(\"API_TOKEN_SIGNING_SEED\")\n\nconfig :my_app_auth, AuthWeb.Accounts.ApiToken, seed: api_token_seed, ttl: 900\n",
		"MyApp.Settings.all()\n|> MyApp.SecurityEnv.config(\n  key_required: config_env() == :prod and Code.ensure_loaded?(MyApp.AuthRepo)\n)\n|> Enum.each(fn {app, settings} -> config(app, settings) end)\n\nif config_env() == :prod do\n",
	}
	for _, want := range wants {
		if strings.Count(got, want) != 1 {
			t.Errorf("want once:\n%s\ngot:\n%s", want, got)
		}
	}
	for _, gone := range []string{"key.(:", "keys.(:oauth)", "System.get_env()", "Secrets.env"} {
		if strings.Contains(got, gone) {
			t.Errorf("still has %q:\n%s", gone, got)
		}
	}
	// A second run adds nothing (the file may get formatted in between, so only markers are counted)
	apply()
	again := read(t, file)
	for _, marker := range []string{runtimeEmailMarker, runtimeApiTokenMarker, "MyApp.SecurityEnv.config("} {
		if strings.Count(again, marker) != 1 {
			t.Errorf("want %q once:\n%s", marker, again)
		}
	}
}

// A project without the settings loader is reported, not silently left unchanged.
func TestRuntimeBlocksNeedSettingsLoader(t *testing.T) {
	a, file := runtimeApp(t)
	write(t, file, "import Config\n")
	if _, err := runtimeEmail(a); err == nil {
		t.Fatal("want an error without Settings.load!")
	}
}

const apiSpecEx = "defmodule X.ApiSpec do\n  def overrides do\n    %{\n      servers: [%{url: \"/\"}]\n    }\n  end\nend\n"

// The web app, every add_api app and the auth app get the scheme; apps reach auth through Settings.
func TestSwaggerAuthCoversApiApps(t *testing.T) {
	a, _ := runtimeApp(t)
	specs := map[string]string{
		"web":  filepath.Join(a.AppDir, "my_app_web/lib/my_app_web/api_spec.ex"),
		"api":  filepath.Join(a.AppDir, "my_app_partner/lib/my_app_partner/api_spec.ex"),
		"auth": filepath.Join(a.AppDir, "my_app_auth/lib/my_app_auth/api_spec.ex"),
	}
	for _, f := range specs {
		write(t, f, apiSpecEx)
	}
	router := filepath.Join(a.AppDir, "my_app_auth/lib/my_app_auth/router.ex")
	write(t, router, "  scope \"/\" do\n  end\n\n  if Application.compile_env(:my_app_auth, :dev_routes) do\n  end\n")
	write(t, filepath.Join(a.AppDir, "my_app_ui/package.json"), "{}")
	for range 2 {
		if err := swaggerAuth(a); err != nil {
			t.Fatal(err)
		}
	}
	through := "\n  defp auth_scheme do\n    auth_url = auth_url()\n"
	authUrl := "\n  defp auth_url do\n    MyApp.Settings.get(\"AUTH_URL\") || Application.get_env(:my_app, :ui, [])[:AUTH_URL] ||\n      \"http://localhost:#{MyApp.Settings.get(\"AUTH_PORT\", \"4001\")}\"\n  end\nend\n"
	for _, name := range []string{"web", "api"} {
		got := read(t, specs[name])
		if strings.Count(got, through) != 1 || !strings.HasSuffix(got, authUrl) || !strings.Contains(got, "servers: [%{url: \"/\"}],\n      components: %{securitySchemes: %{\"auth\" => auth_scheme()}},\n      security: [%{\"auth\" => []}]\n") {
			t.Errorf("%s spec:\n%s", name, got)
		}
	}
	own := read(t, specs["auth"])
	if !strings.Contains(own, "    auth_url = \"\"\n") || strings.Contains(own, "defp auth_url") || strings.Contains(own, "# Swagger UI's Authorize button") {
		t.Errorf("auth spec:\n%s", own)
	}
	routes := "  if Application.compile_env(:imm_spec_n_swag, :serve_swagger, true) do\n    scope \"/\" do\n      get(\"/openapi.json\", ImmSpecNSwag.Spec, app: :my_app_auth, spec: AuthWeb.ApiSpec)\n"
	if got := read(t, router); strings.Count(got, routes) != 1 || !strings.Contains(got, "    end\n  end\n\n  if Application.compile_env(:my_app_auth, :dev_routes) do\n") {
		t.Errorf("router:\n%s", got)
	}
}
