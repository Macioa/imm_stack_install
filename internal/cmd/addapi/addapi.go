// Package addapi ports commands/immutable_add_api.ts.
package addapi

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/flags"
	"github.com/Macioa/imm_stack_install/internal/gen/api"
	"github.com/Macioa/imm_stack_install/internal/history"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/names"
)

var strip = regexp.MustCompile(`[^a-z0-9_]`)

func Run(args []string) error {
	pos := flags.Positional(args)
	if len(pos) == 0 {
		return fmt.Errorf("usage: imm_stack_install -add_api <api_name> [port] [-quick]")
	}
	apiName := strip.ReplaceAllString(strings.ToLower(pos[0]), "")
	port := 0
	if len(pos) > 1 {
		p, err := strconv.Atoi(pos[1])
		if err != nil || p < 1024 || p > 65535 {
			return fmt.Errorf("invalid port: %s. Port must be between 1024 and 65535", pos[1])
		}
		port = p
	}
	app, err := cmdutil.App()
	if err != nil {
		return err
	}
	cmdutil.Quick(args, app.AppNameSnake, "add_api")
	if err := cmdutil.NameInUse([]string{filepath.Join(app.AppDir, app.AppNameSnake+"_"+apiName)}, "API", apiName); err != nil {
		return err
	}
	suffix := ""
	if port != 0 {
		suffix = " on port " + strconv.Itoa(port)
	}
	logx.Log(1, "GREEN", "\n Generating Web API: "+app.AppNameSnake+"_"+apiName+suffix+"\n")
	a := api.ResolvePort(api.ApiAppData{
		AppData:      app,
		ApiNameSnake: apiName,
		ApiNameCamel: names.ToUpperCamel(apiName) + "Web",
		ApiPort:      port,
	})
	err = cmdutil.Command(func() error {
		if err := api.AddApi(a); err != nil {
			return err
		}
		return history.Write(app.UmbrellaDir, "add_api_"+apiName)
	})
	if err != nil {
		return err
	}
	logx.Log(1, "GREEN", "\n\nWeb API Generation Complete.\n\nGenerated "+a.Name()+"\n")
	return nil
}
