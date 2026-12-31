package auth

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestNoticeMailerStartsAfterEndpointOnce(t *testing.T) {
	a, _ := runtimeApp(t)
	a.AuthLibDir = filepath.Join(a.AppDir, "my_app_auth", "lib", "my_app_auth")
	file := filepath.Join(a.AuthLibDir, "application.ex")
	write(t, file, "  @moduledoc \"Starts its telemetry and endpoint.\"\n    children = [\n      AuthWeb.Telemetry,\n      AuthWeb.Endpoint\n    ]\n")
	for i := 0; i < 2; i++ {
		if err := noticeMailer(a); err != nil {
			t.Fatal(err)
		}
	}
	want := "  @moduledoc \"Starts its telemetry, endpoint and the mailer of admin notices.\"\n    children = [\n      AuthWeb.Telemetry,\n      AuthWeb.Endpoint,\n        AuthWeb.Accounts.NoticeMailer\n    ]\n"
	if got := read(t, file); got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestAssetStreamConfigUsesAuthAdapters(t *testing.T) {
	a, _ := runtimeApp(t)
	file := filepath.Join(a.UmbrellaDir, "config", "config.exs")
	write(t, file, "  auth: MyAppWeb.AssetStream.Auth,\n  token: MyAppWeb.AssetStream.Token,\n  catalog: MyApp.AssetStream.Catalog\n")
	if _, err := assetStreamConfig(a); err != nil {
		t.Fatal(err)
	}
	if got := read(t, file); got != "  auth: AuthWeb.AssetStream.Auth,\n  token: AuthWeb.AssetStream.Token,\n  catalog: MyApp.AssetStream.Catalog\n" {
		t.Fatal(got)
	}
	if !assetStreamFile(a, "apps/my_app_auth/lib/my_app_auth/asset_stream/token.ex") || assetStreamFile(a, "apps/my_app_auth/lib/my_app_auth/router.ex") {
		t.Fatal("asset stream files")
	}
}

func TestTestConfigListsAuthOriginAndStopsNotices(t *testing.T) {
	a, _ := runtimeApp(t)
	a.ApiPort, a.ApiPortEnv = 4005, "AUTH_PORT"
	file := filepath.Join(a.UmbrellaDir, "config", "test", "config.exs")
	write(t, file, "import Config\n")
	if _, err := testConfig(a); err != nil {
		t.Fatal(err)
	}
	got := read(t, file)
	for _, want := range []string{"config :my_app, :ui, AUTH_URL: \"http://localhost:#{System.get_env(\"AUTH_PORT\", \"4005\")}\"\n", "config :my_app_auth, :notice_mailer, false\n", "    browser_launch_timeout: 30_000\n  ]\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}
