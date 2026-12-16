package auth

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
)

func write(t *testing.T, file, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, file string) string {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// The admin app gets the "admin" access tag; a gen'd sse pipeline loses its sse_token plug and function.
func TestAppAuthAdmin(t *testing.T) {
	dir := t.TempDir()
	a := appdata.AppData{AppDir: dir, AppNameSnake: "my_app"}
	app := filepath.Join(dir, "my_app_admin")
	write(t, filepath.Join(app, "mix.exs"), "      {:my_app, in_umbrella: true},\n    ]\n")
	write(t, filepath.Join(app, "lib/my_app_admin/router.ex"), "  pipeline :api do\n    plug(:accepts, [\"json\"])\n  end\n\n  pipeline :sse do\n    plug(:sse_token)\n  end\n\n  defp sse_token(conn, _opts) do\n    conn\n  end\n")
	write(t, filepath.Join(app, "lib/my_app_admin/endpoint.ex"), "  socket(\"/socket\", MyAppAdmin.UserSocket,\n    websocket: true,\n    longpoll: false\n  )\n")
	write(t, filepath.Join(app, "lib/channels/user_socket.ex"), "  The socket at /socket: accepts every connection; x\n  def connect(_params, socket, _connect_info) do\n    {:ok, socket}\n  end\n\n  def id(_socket), do: nil\nend\n")
	for range 2 { // idempotent
		if err := AppAuth(a, "admin"); err != nil {
			t.Fatal(err)
		}
	}
	checks := map[string]string{
		"mix.exs":                      "      {:my_app, in_umbrella: true},\n      {:my_app_auth, in_umbrella: true},\n    ]\n",
		"lib/my_app_admin/router.ex":   "  pipeline :api do\n    plug(:accepts, [\"json\"])\n    plug(AuthWeb.Plugs.ApiAuth)\n    plug(AuthWeb.Plugs.RequireAccess, tag: :admin)\n  end\n\n  pipeline :sse do\n    plug(AuthWeb.Plugs.ApiAuth)\n  end\n",
		"lib/my_app_admin/endpoint.ex": "  socket(\"/socket\", MyAppAdmin.UserSocket, AuthWeb.SocketAuth.socket_options())\n",
		"lib/channels/user_socket.ex":  "  The socket at /socket: signed-in admins only (the \"admin\" access tag), by the HttpOnly access cookie (see AuthWeb.SocketAuth); x\n  def connect(params, socket, connect_info),\n    do: AuthWeb.SocketAuth.connect(params, socket, connect_info, tags: [\"admin\"])\n\n  def id(socket), do: AuthWeb.SocketAuth.id(socket)\nend\n",
	}
	for rel, want := range checks {
		if got := read(t, filepath.Join(app, rel)); got != want {
			t.Errorf("%s:\n%s\nwant:\n%s", rel, got, want)
		}
	}
}
