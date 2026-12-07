package adddb

import (
	"github.com/Macioa/imm_stack_install/internal/gen/adddb"
	"github.com/Macioa/imm_stack_install/internal/gen/api"
	"github.com/Macioa/imm_stack_install/internal/gen/auth"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
)

// init wires add_db into -add_auth: auth.AddDb is add_db(appData, "auth", { usedBy, movePackages:
// false }), and auth.PackagesToDepManager moves packages once at add_auth's end. Linked whenever
// internal/commands registers -add_db.
func init() {
	auth.AddDb = func(a api.ApiAppData, name string, usedBy []string) error {
		return adddb.AddDb(a.AppData, name, adddb.Options{UsedBy: usedBy, SkipMovePackages: true})
	}
	auth.PackagesToDepManager = func(a api.ApiAppData) error {
		_, err := components.InjectPackagesToDepManager(a.AppData)
		return err
	}
}
