// Package gentemplate ports commands/immutable_gen_template.ts: turns existing code into a
// template literal with entity and app names replaced by ${...} placeholders.
package gentemplate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/names"
)

func Run(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("please provide an entity name and filepath as arguments")
	}
	path, _ := filepath.Abs(args[1])
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	cwd, _ := os.Getwd()
	app, _ := appdata.Read(cwd)
	logx.Log(1, "GREEN", "Generating from existing code...")
	logx.Log(2, "BLUE", "     Entity: "+args[0]+". File: "+path)
	logx.Log(1, "GREEN", "\n\nResult:\n")
	logx.Log(1, "BLUE", Create(names.FromSingularSnake(args[0]), app, string(raw)))
	logx.Log(1, "GREEN", "\n Complete.")
	return nil
}

// Create mirrors createTemplate: entity names in reverse key order, then the app name.
// The TS replaces AppNameCamel once per app key; only the first pass (${AppNameCamel}) matches.
func Create(n names.Names, app appdata.AppData, file string) string {
	entity := [][2]string{ // Object.keys(names).reverse(), singleChar removed
		{"pluralUpperCamel", n.PluralUpperCamel},
		{"pluralLowerCamel", n.PluralLowerCamel},
		{"singleCAPS", n.SingleCAPS},
		{"singleUpperCamel", n.SingleUpperCamel},
		{"singleLowerCamel", n.SingleLowerCamel},
		{"pluralSnake", n.PluralSnake},
		{"singleSnake", n.SingleSnake},
	}
	out := strings.ReplaceAll(file, `\`, `\\`)
	for _, kv := range entity {
		if kv[1] != "" {
			out = strings.ReplaceAll(out, kv[1], "${"+kv[0]+"}")
		}
	}
	if app.AppNameCamel != "" {
		out = strings.ReplaceAll(out, app.AppNameCamel, "${AppNameCamel}")
	}
	return out
}
