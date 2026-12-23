package securegen

import (
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
)

func TestRuntimeVaultReadsSettings(t *testing.T) {
	a := appdata.FromSnake("my_app", t.TempDir(), "postgres")
	want := "\n# ** VAULT **\nif config_env() == :prod do\n  config :my_app, MyApp.Vault,\n" +
		"    token_seed: MyApp.Settings.fetch!(\"VAULT_TOKEN_SEED\"),\n    encryption_key: MyApp.Settings.fetch!(\"VAULT_ENCRYPTION_KEY\"),\n" +
		"    origin: MyApp.Settings.fetch!(\"VAULT_ORIGIN\")\n\n  config :my_app, CORSPlug,\n    origin:\n      Enum.uniq([\n" +
		"        MyApp.Settings.fetch!(\"VAULT_ORIGIN\") | List.wrap(Application.get_env(:my_app, CORSPlug)[:origin])\n      ])\nend\n"
	if got := render("runtime_vault", appVars(a)); got != want {
		t.Fatalf("runtime vault:\n%s", got)
	}
}
