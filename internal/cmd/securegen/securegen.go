// Package securegen ports commands/immutable_secure_gen.ts and composite/secure_gen/command.ts.
package securegen

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/flags"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	gen "github.com/Macioa/imm_stack_install/internal/gen/securegen"
	"github.com/Macioa/imm_stack_install/internal/history"
	"github.com/Macioa/imm_stack_install/internal/logx"
)

const UsageLine = "-secure_gen <secure_genfile_path> [-quick]   Generate a secure entity (vault) from a secure genfile; needs add_auth"

// Run generates a secure entity from a secure genfile.
func Run(args []string) error {
	pos := flags.Positional(args)
	if len(pos) == 0 {
		return fmt.Errorf("please provide the secure genfile path as an argument")
	}
	path, _ := filepath.Abs(pos[0])
	cwd, _ := os.Getwd()
	app, ok := appdata.Read(cwd)
	snake := app.AppNameSnake
	if !ok || snake == "" {
		snake = "app"
	}
	cmdutil.Quick(args, snake, "secure_gen")
	logx.Log(1, "GREEN", "\n\n Reading secure genfile...\n\n")
	g, err := gen.Read(path, app, ok)
	if err != nil {
		return err
	}
	if err := gen.RequireAuthApp(g); err != nil {
		return err
	}
	history.SetUmbrella(app.UmbrellaDir)
	fsgen.Umbrella = app.UmbrellaDir
	err = cmdutil.Command(func() error {
		logx.Log(1, "BLUE", "\nGenerating vault server components...")
		if err := gen.GenServer(g); err != nil {
			return err
		}
		logx.Log(1, "BLUE", "\nGenerating vault origin and front end components...")
		return gen.GenFrontEnd(g)
	})
	if err != nil {
		return err
	}
	_ = history.Write(app.UmbrellaDir, "secure_generate_"+g.Name.SingleSnake)
	logx.Log(1, "GREEN", "\nSecure generation complete.\n\nGenerated "+g.Name.PluralUpperCamel+" vault")
	logx.Log(1, "TEAL", "    in "+app.AppNameCaps+" App\n")
	logx.Log(2, "YELLOW", "\nRun migrations, then start the vault origin next to the UI:")
	logx.Log(4, "BLUE", "    mix ecto.migrate")
	logx.Log(4, "BLUE", "    node apps/"+app.AppNameSnake+"_vault/server.mjs   (http://localhost:4100)\n")
	return nil
}
