// Package addauth ports commands/immutable_add_auth.ts.
package addauth

import (
	"fmt"
	"strconv"

	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/flags"
	"github.com/Macioa/imm_stack_install/internal/gen/api"
	"github.com/Macioa/imm_stack_install/internal/gen/auth"
	"github.com/Macioa/imm_stack_install/internal/history"
	"github.com/Macioa/imm_stack_install/internal/logx"
)

func Run(args []string) error {
	pos := flags.Positional(args)
	if len(pos) > 1 {
		return fmt.Errorf("usage: imm_stack_install -add_auth [port] [-quick]")
	}
	port := 0
	if len(pos) == 1 {
		p, err := strconv.Atoi(pos[0])
		if err != nil || p < 1024 || p > 65535 {
			return fmt.Errorf("invalid port: %s. Port must be between 1024 and 65535", pos[0])
		}
		port = p
	}
	app, err := cmdutil.App()
	if err != nil {
		return err
	}
	cmdutil.Quick(args, app.AppNameSnake, "add_auth")
	logx.Log(1, "GREEN", "\n Generating Auth API: "+app.AppNameSnake+"_auth\n")
	a := api.ResolvePort(api.ApiAppData{AppData: app, ApiNameSnake: "auth", ApiNameCamel: "AuthWeb", ApiPort: port})
	err = cmdutil.Command(func() error {
		if err := auth.AddAuth(a); err != nil {
			return err
		}
		return history.Write(app.UmbrellaDir, "add_auth_auth")
	})
	if err != nil {
		return err
	}
	logx.Log(1, "GREEN", "\n\nAuth API Generation Complete.\n\nGenerated "+a.Name()+"\n")
	return nil
}
