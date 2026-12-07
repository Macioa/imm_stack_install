package channel

import (
	"testing"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/names"
)

// Every template renders: a ${} without a value panics.
func TestTemplatesRender(t *testing.T) {
	n, a := names.FromSingularSnake("room"), appdata.FromCamel("MyApp", t.TempDir(), "sqlite")
	for _, name := range []string{"gen_demo_component", "gen_phx_channel", "gen_phx_channel_cluster_test", "gen_phx_channel_test", "gen_react_channel"} {
		_ = render(name, vars(n, a))
	}
	_ = render("gen_phx_channel_case", vars(n, a))
}
