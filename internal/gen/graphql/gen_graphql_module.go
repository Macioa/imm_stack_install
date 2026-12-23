// Package graphql ports generators/add_graphql, injectors/add_graphql, composite/add_graphql and
// readers/get_graphql_sources.ts: a GraphQL server (imm_ql) over the schemas the APIs use.
package graphql

import (
	"embed"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

//go:embed templates/*.tmpl
var templates embed.FS

func render(name string, vars tmpl.Vars) string {
	raw, err := templates.ReadFile("templates/" + name + ".tmpl")
	if err != nil {
		panic(err)
	}
	return tmpl.Must(string(raw), vars)
}

func moduleContent(a appdata.AppData) string {
	return render("graphql_module", tmpl.Vars{"AppNameSnake": a.AppNameSnake, "AppNameCamel": a.AppNameCamel})
}

// GenGraphqlModule ports gen_graphql_module: the server's ImmQL module, with a blank whitelist and
// blacklist. It is written once, so a rerun keeps the edited lists.
func GenGraphqlModule(a appdata.AppData) (string, error) {
	return fsgen.GenerateOnce(appdata.GraphqlNames(a).GraphqlLib, "graphql.ex", moduleContent(a), "gen_graphql_module")
}
