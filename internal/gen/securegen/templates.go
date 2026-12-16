package securegen

import (
	"embed"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Templates are the TS template literals, copied with go run ./tools/tmplx. Nested literals and
// expressions that hold a } are named placeholders, computed in Go.
//
//go:embed templates/*.tmpl
var templates embed.FS

func render(name string, vars tmpl.Vars) string {
	raw, err := templates.ReadFile("templates/" + name + ".tmpl")
	if err != nil {
		panic(err)
	}
	return tmpl.Must(string(raw), vars)
}

// appVars are the AppData values the templates name, bare and as AppData.<field>.
func appVars(a appdata.AppData) tmpl.Vars {
	return tmpl.Vars{
		"AppNameCamel":                   a.AppNameCamel,
		"AppNameSnake":                   a.AppNameSnake,
		"AppData.AppNameCamel":           a.AppNameCamel,
		"AppData.AppNameSnake":           a.AppNameSnake,
		"generator.AppData.AppNameCamel": a.AppNameCamel,
	}
}
