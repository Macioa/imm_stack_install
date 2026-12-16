package gen

import (
	"testing"

	"github.com/Macioa/imm_stack_install/internal/genfile"
)

func TestRequireTenantSupport(t *testing.T) {
	dir := t.TempDir()
	g := genfile.Generator{Tenant: true, Db: "extra"}
	g.App.AuthAppDir = dir + "/missing"
	g.Target.Db.Main = true
	check := func(want string) {
		t.Helper()
		err := requireTenantSupport(g)
		if (want == "") != (err == nil) || (err != nil && err.Error() != want) {
			t.Fatalf("got %v, want %q", err, want)
		}
	}
	check("tenant: true needs the auth app: run immutable -add_auth first")
	g.App.AuthAppDir = dir
	check("")
	g.Generate.LiveRequests = &genfile.LiveRequests{}
	check("tenant: true does not work with live or liveRequests, which would send every account's rows: remove them")
	g.Generate.LiveRequests = nil
	g.Target.Db.Main = false
	check(`tenant: true works only with the main database, not db: "extra"`)
	g.Tenant = false
	check("")
}
