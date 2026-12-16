// Package securegenfile ports commands/immutable_secure_genfile.ts and composite/secure_genfile/command.ts.
package securegenfile

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/flags"
	"github.com/Macioa/imm_stack_install/internal/gen/securegen"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/names"
)

const UsageLine = "-secure_genfile <name> [-quick]   Create a secure genfile (.secure_genfile_<name>.ts); set auth_tags, then run -secure_gen"

// Name ports secure_genfile_name.
func Name(genName string) string { return ".secure_genfile_" + genName + ".ts" }

// Run creates .secure_genfile_<name>.ts in the current dir; an existing one is kept as it is.
func Run(args []string) error {
	pos := flags.Positional(args)
	if len(pos) == 0 || pos[0] == "" {
		return fmt.Errorf("please provide a name as an argument")
	}
	genName := pos[0]
	cwd, _ := os.Getwd()
	filename := Name(genName)
	file := filepath.Join(cwd, filename)
	app, ok := appdata.Read(cwd)
	snake := app.AppNameSnake
	if !ok || snake == "" {
		snake = "app"
	}
	cmdutil.Quick(args, snake, "secure_genfile")
	if _, err := os.Stat(file); err == nil {
		logx.Log(1, "YELLOW", "\n"+filename+" already exists: edit it, then run -secure_gen\n")
		return nil
	}
	if err := os.WriteFile(file, []byte(securegen.SecureGenfileTemplate(names.FromSingularSnake(genName))), 0o644); err != nil {
		return err
	}
	logx.Log(1, "GREEN", "\nCreated "+filename)
	logx.Log(1, "BLUE", "    in "+file)
	logx.Log(2, "YELLOW", "\nSet auth_tags (required), then: immutable -secure_gen "+filename+"\n")
	return nil
}
