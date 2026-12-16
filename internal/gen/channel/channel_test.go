package channel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/names"
)

// Every template renders: a ${} without a value panics.
func TestTemplatesRender(t *testing.T) {
	n, a := names.FromSingularSnake("room"), appdata.FromCamel("MyApp", t.TempDir(), "sqlite")
	for _, name := range []string{"gen_demo_component", "gen_phx_channel_cluster_test", "gen_phx_channel_test", "gen_react_channel"} {
		_ = render(name, vars(n, a))
	}
	_ = render("gen_phx_channel_case", vars(n, a))
}

// With a tenant repo (put_account_id), a join limits the channel's queries to the socket's account.
func TestGenPhxChannelTenant(t *testing.T) {
	n, a := names.FromSingularSnake("room"), appdata.FromCamel("MyApp", t.TempDir(), "sqlite")
	file, err := GenPhxChannel(n, a)
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := os.ReadFile(file)
	if !strings.Contains(string(plain), "true -> {:ok, socket}") || strings.Contains(string(plain), "join_account") {
		t.Fatal(string(plain))
	}
	repo := filepath.Join(a.LibDir, "lib", a.AppNameSnake, "repo.ex")
	_ = os.MkdirAll(filepath.Dir(repo), 0o755)
	_ = os.WriteFile(repo, []byte("def put_account_id(id), do: id"), 0o644)
	if _, err := GenPhxChannel(n, a); err != nil {
		t.Fatal(err)
	}
	tenant, _ := os.ReadFile(file)
	if !strings.Contains(string(tenant), "true -> join_account(socket)") || !strings.Contains(string(tenant), "  end\n\n  @doc \"Limits this channel's queries to the account the socket connected with.\"\n  def join_account(socket) do\n    MyApp.Repo.put_account_id(socket.assigns[:account_id])") {
		t.Fatal(string(tenant))
	}
}
