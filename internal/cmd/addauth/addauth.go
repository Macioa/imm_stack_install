// Package addauth ports commands/immutable_add_auth.ts and composite/add_auth/command.ts.
package addauth

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/flags"
	"github.com/Macioa/imm_stack_install/internal/gen/api"
	"github.com/Macioa/imm_stack_install/internal/gen/auth"
	"github.com/Macioa/imm_stack_install/internal/history"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/names"
)

const usage = "usage: imm_stack_install -add_auth [ui_name ...] [port] [-quick]"

var digits = regexp.MustCompile(`^\d+$`)

// toUiName: same naming as add_ui (admin -> admin_ui); mobile apps keep their name.
func toUiName(arg string) string {
	c := names.ToCleanSnake(arg)
	if strings.HasSuffix(c, "_ui") || c == "mobile" || strings.HasSuffix(c, "_mobile") {
		return c
	}
	return c + "_ui"
}

// parseArgs: a number is the auth API port; every other argument names a UI.
func parseArgs(args []string) (uiNames []string, port int, err error) {
	ports := []string{}
	for _, a := range args {
		if digits.MatchString(a) {
			ports = append(ports, a)
		}
	}
	if len(ports) > 1 {
		return nil, 0, fmt.Errorf(usage)
	}
	for _, a := range args {
		if len(ports) == 0 || a != ports[0] {
			uiNames = append(uiNames, toUiName(a))
		}
	}
	if len(ports) == 1 {
		port, _ = strconv.Atoi(ports[0])
		if port < 1024 || port > 65535 {
			return nil, 0, fmt.Errorf("invalid port: %s. Port must be between 1024 and 65535", ports[0])
		}
	}
	return uiNames, port, nil
}

// resolveUiDirs resolves the named UIs to their dirs (every UI and mobile app when none are named).
func resolveUiDirs(a appdata.AppData, uiNames []string) ([]string, error) {
	all := append(append([]string{}, a.UiDirs...), a.MobileDirs...)
	if len(uiNames) == 0 {
		return all, nil
	}
	dirs, missing := []string{}, []string{}
	for _, ui := range uiNames {
		d := filepath.Join(a.AppDir, a.AppNameSnake+"_"+ui)
		dirs = append(dirs, d)
		if !contains(all, d) {
			missing = append(missing, d)
		}
	}
	if len(missing) > 0 {
		bases := []string{}
		for _, d := range all {
			bases = append(bases, filepath.Base(d))
		}
		have := strings.Join(bases, ", ")
		if have == "" {
			have = "none"
		}
		return nil, fmt.Errorf("Unknown UI: %s\nUIs in this project: %s", strings.Join(missing, ", "), have)
	}
	return dirs, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func Run(args []string) error {
	uiNames, port, err := parseArgs(flags.Positional(args))
	if err != nil {
		return err
	}
	app, err := cmdutil.App()
	if err != nil {
		return err
	}
	uiDirs, err := resolveUiDirs(app, uiNames)
	if err != nil {
		return err
	}
	cmdutil.Quick(args, app.AppNameSnake, "add_auth")
	onPort := ""
	if port != 0 {
		onPort = fmt.Sprintf(" on port %d", port)
	}
	logx.Log(1, "GREEN", "\n\n Generating Auth API: "+app.AppNameSnake+"_auth"+onPort+"\n\n")
	a := api.ResolvePort(api.ApiAppData{AppData: app, ApiNameSnake: "auth", ApiNameCamel: "AuthWeb", ApiPort: port})
	err = cmdutil.Command(func() error {
		if err := auth.AddAuth(a, uiDirs); err != nil {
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
