// Package links ports commands/immutable_links.ts.
package links

import (
	_ "embed"
	"fmt"
	"os"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

//go:embed links.tmpl
var template string

func Run([]string) error {
	cwd, _ := os.Getwd()
	app, _ := appdata.Read(cwd)
	fmt.Println(tmpl.Must(template, tmpl.Vars{"prefix": app.UmbrellaDir + "/", "appname": app.AppNameCamel}))
	return nil
}
