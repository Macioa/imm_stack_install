// Package addui ports commands/immutable_add_ui.ts.
package addui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/authui"
	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/flags"
	"github.com/Macioa/imm_stack_install/internal/gen/ui"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/names"
)

func Run(args []string) error {
	pos := flags.Positional(args)
	if len(pos) == 0 {
		return fmt.Errorf("usage: imm_stack_install -add_ui <ui_name> [-quick]\n\nExample: imm_stack_install -add_ui billing (creates <app>_billing_ui)\n\nadmin writes no UI: the admin UI is the Admin tab at /dev/dashboard/admin (add_auth)")
	}
	name := ToUiName(pos[0])
	app, err := cmdutil.App()
	if err != nil {
		return err
	}
	if name == "admin_ui" {
		return pointToAdminDashboard(app)
	}
	if dir := filepath.Join(app.AppDir, app.AppNameSnake+"_"+name); exists(dir) {
		return fmt.Errorf("UI name %q is already in use (%s). Choose a unique name", name, dir)
	}
	cmdutil.Quick(args, app.AppNameSnake, "add_ui")
	logx.Log(1, "GREEN", "\n Adding new UI: "+app.AppNameSnake+"_"+name+"\n")
	if err := cmdutil.Command(func() error { return ui.AddUi(app, name) }); err != nil {
		return err
	}
	logx.Log(2, "GREEN", "\n\nNew UI added: "+app.AppNameSnake+"_"+name+"\n")
	return nil
}

// pointToAdminDashboard: admin writes no UI, the admin UI is the Admin tab of the auth app's LiveDashboard.
func pointToAdminDashboard(app appdata.AppData) error {
	msg := "\n\n The admin UI is the Admin tab of the auth app's LiveDashboard. Run immutable -add_auth, then open /dev/dashboard/admin\n\n"
	if authui.HasAuthUI(app) {
		msg = "\n\n The admin UI is the Admin tab of the auth app's LiveDashboard: /dev/dashboard/admin\n\n"
	}
	logx.Log(1, "GREEN", msg)
	return nil
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// ToUiName ports toUiName: every UI's name ends in _ui (add_ui admin creates <app>_admin_ui).
func ToUiName(arg string) string {
	n := names.ToCleanSnake(arg)
	if strings.HasSuffix(n, "_ui") {
		return n
	}
	return n + "_ui"
}
