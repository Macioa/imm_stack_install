// Package addui ports commands/immutable_add_ui.ts.
package addui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/flags"
	"github.com/Macioa/imm_stack_install/internal/gen/ui"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/names"
)

func Run(args []string) error {
	pos := flags.Positional(args)
	if len(pos) == 0 {
		return fmt.Errorf("usage: imm_stack_install -add_ui <ui_name> [-quick]\n\nExample: imm_stack_install -add_ui admin (creates <app>_admin_ui)")
	}
	name := ToUiName(pos[0])
	app, err := cmdutil.App()
	if err != nil {
		return err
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

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// ToUiName ports toUiName: every UI's name ends in _ui (add_ui admin creates <app>_admin_ui).
func ToUiName(arg string) string {
	n := names.ToCleanSnake(arg)
	if strings.HasSuffix(n, "_ui") {
		return n
	}
	return n + "_ui"
}
