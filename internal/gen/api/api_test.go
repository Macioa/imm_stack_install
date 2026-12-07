package api

import (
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
