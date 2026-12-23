package channel

import (
	"strings"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/names"
)

func TestChannelCaseAliasesSandbox(t *testing.T) {
	n, a := names.FromSingularSnake("room"), appdata.FromCamel("MyApp", t.TempDir(), "sqlite")
	out := render("gen_phx_channel_case", vars(n, a))
	for _, want := range []string{
		"defmodule MyAppWeb.ChannelCase do\n  @moduledoc \"\"\"\n  The test case for the web app's channels. Its tests are tagged :db, and use a sandboxed\n" +
			"  connection, unless `db: false` is given.\n  \"\"\"\n  use ExUnit.CaseTemplate\n",
		"  alias Ecto.Adapters.SQL.Sandbox\n\n  setup tags do\n    if tags[:db] do\n      pid = Sandbox.start_owner!(MyApp.Repo, shared: not tags[:async])\n" +
			"      on_exit(fn -> Sandbox.stop_owner(pid) end)\n    end\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("channel case lacks %q:\n%s", want, out)
		}
	}
}
