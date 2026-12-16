// Package addmobile ports commands/immutable_add_mobile.ts and composite/add_mobile/command.ts.
package addmobile

import (
	"fmt"
	"os"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/authui"
	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/flags"
	"github.com/Macioa/imm_stack_install/internal/gen/mobile"
	"github.com/Macioa/imm_stack_install/internal/history"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/progress"
)

var usage = []string{
	"Usage: imm_stack_install -add_mobile [name] [-quick]",
	"Example: imm_stack_install -add_mobile             # <app>_mobile (component mobile)",
	"Example: imm_stack_install -add_mobile driver      # <app>_driver_mobile (component driver_mobile)",
}

// nameInUse ports exit_if_name_in_use: any existing path means the name is taken.
func nameInUse(paths []string, label, name string) error {
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return fmt.Errorf("Error: %s name %q is already in use (%s). Choose a unique name.", label, name, p)
		}
	}
	return nil
}

func Run(args []string) error {
	nameArg := ""
	if pos := flags.Positional(args); len(pos) > 0 {
		nameArg = pos[0]
	}
	for _, a := range args {
		if a == "-h" || a == "--help" {
			fmt.Println(strings.Join(usage, "\n"))
			return nil
		}
	}
	app, err := cmdutil.App()
	if err != nil {
		return err
	}
	n := mobile.Names(app, nameArg)
	if err := nameInUse([]string{n.Dir}, "Mobile app", n.Name); err != nil {
		return err
	}
	cmdutil.Quick(args, app.AppNameSnake, "add_mobile")
	logx.Log(1, "GREEN", "\n\n Adding mobile app "+n.App+"\n\n")
	if page, perr := progress.StartWeb("Immutable Stack add_mobile"); perr != nil {
		fmt.Println("  progress page unavailable: " + perr.Error())
	} else if page != "" {
		fmt.Println("  progress page " + page)
	}
	err = cmdutil.Command(func() error {
		if err := mobile.AddMobile(app, nameArg); err != nil {
			return err
		}
		if authui.HasAuthUI(app) {
			if err := mobile.AddAuthToMobile(app, n.Dir, 0); err != nil {
				return err
			}
		}
		return history.Write(app.UmbrellaDir, "add_mobile_"+n.Name)
	})
	progress.Complete(err)
	if err != nil {
		return err
	}
	logx.Log(1, "GREEN", strings.Join([]string{
		"\n\nMobile app added: apps/" + n.App + " (component " + n.Name + ").",
		"  cd apps && pnpm start:" + n.Name + "           # Expo dev server: a (Android), w (web)",
		"  immutable -release prod " + n.Name + "         # Android .apk/.aab dockerfile",
		"  immutable -release prod " + n.Name + " ios     # the iOS steps (macOS and Xcode)\n",
	}, "\n"))
	return nil
}
