package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
)

func TestWithComponent(t *testing.T) {
	in := "config :imm_release_manager, components: [web: :a_web, ui: :a_ui]\n"
	want := "config :imm_release_manager, components: [web: :a_web, ui: :a_ui, admin_ui: :a_admin_ui]\n"
	if got := withComponent("admin_ui", "a_admin_ui", ":a_admin_ui")(in); got != want {
		t.Fatalf("got %q", got)
	}
	if got := withComponent("ui", "a_ui", ":a_ui")(in); got != in {
		t.Fatalf("dup added: %q", got)
	}
}

func TestUiActionDoc(t *testing.T) {
	want := "  @doc \"Serves the shop_ui UI: its built index.html, a redirect to its own server, or 404.\"\n  def shop_ui(conn, _params), do: serve_ui(conn, \"shop_ui\")\n"
	if got := uiAction("shop_ui", "shop_ui"); got != want {
		t.Fatalf("got %q", got)
	}
}

const olderController = "defmodule AWeb.PageController do\n  def index(conn, _params), do: serve_ui(conn, \"ui\")\n\n  # The UI's build in priv/static when this release holds it. A web release without UIs (each\n  # UI its own server) redirects to the UI's server when <UI>_URL is set, or answers 404.\n  defp serve_ui(conn, ui) do\n    conn\n  end\nend\n"

// The action goes above serve_ui, and above the comment older controllers have over it.
func TestPageControllerInjection(t *testing.T) {
	a := appdata.AppData{AppDir: t.TempDir(), AppNameSnake: "a", AppNameCamel: "A"}
	file := filepath.Join(a.AppDir, "a_web/lib/a_web/controllers/page_controller.ex")
	action := uiAction("shop_ui", "shop_ui")
	cases := map[string]string{
		olderController: "def index(conn, _params), do: serve_ui(conn, \"ui\")\n" + action + "\n  # The UI's build in priv/static when",
		strings.Replace(olderController, "  # The UI's build in priv/static when this release holds it. A web release without UIs (each\n  # UI its own server) redirects to the UI's server when <UI>_URL is set, or answers 404.\n", "", 1): "def index(conn, _params), do: serve_ui(conn, \"ui\")\n" + action + "\n  defp serve_ui(conn, ui) do",
		"defmodule AWeb.PageController do\n  def index(conn, _params), do: conn\nend\n": action + "\n  defp serve_ui(conn, ui) do\n    path = Path.join([:code.priv_dir(:a_web), \"static\", ui, \"index.html\"])\n\n    cond do\n      File.regular?(path) -> conn |> put_resp_content_type(\"text/html\") |> send_file(200, path)\n      url = A.Settings.get(\"#{String.upcase(ui)}_URL\") -> redirect(conn, external: url)\n",
	}
	for in, want := range cases {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(in), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := InjectPageController(a, "shop_ui"); err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(file)
		if !strings.Contains(string(raw), want) {
			t.Errorf("got:\n%s\nwant it to hold:\n%s", raw, want)
		}
	}
}
