// Package addui ports commands/immutable_add_ui.ts.
package addui

import (
	"fmt"

	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/flags"
	"github.com/Macioa/imm_stack_install/internal/gen/ui"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/names"
)

func Run(args []string) error {
	pos := flags.Positional(args)
	if len(pos) == 0 {
		return fmt.Errorf("usage: imm_stack_install -add_ui <ui_name> [-quick]\n\nExample: imm_stack_install -add_ui admin")
	}
	name := names.ProjectName(pos[0])
	app, err := cmdutil.App()
	if err != nil {
		return err
	}
	cmdutil.Quick(args, app.AppNameSnake, "add_ui")
	logx.Log(1, "GREEN", "\n Adding new UI: "+app.AppNameSnake+"_"+name+"\n")
	if err := cmdutil.Command(func() error { return ui.AddUi(app, name) }); err != nil {
		return err
	}
	logx.Log(2, "GREEN", "\n\nNew UI added: "+app.AppNameSnake+"_"+name+"\n")
	return nil
}
