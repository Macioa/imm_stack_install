package react

import (
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

var jsToInput = map[string]string{
	"string": "text", "number": "number", "boolean": "checkbox",
	"date": "date", "email": "email", "password": "password",
}

const inputTypeKey = `JsToInputType[type as keyof typeof JsToInputType] || "text"`

func demoDir(g genfile.Generator) string {
	return filepath.Join(g.App.LibDir, "lib/typescript/components/"+g.Name.SingleLowerCamel+"/")
}

func genCreateDemo(g genfile.Generator, types genfile.Types) (string, error) {
	fields := []string{}
	for _, f := range typeTS(types, "TsType", "ImmutableGlobal") {
		input := jsToInput[f.Value]
		if input == "" {
			input = "text"
		}
		fields = append(fields, render("demo_create_field", tmpl.Vars{"name": f.Key, "singleLowerCamel": g.Name.SingleLowerCamel, inputTypeKey: input}))
	}
	v := tmpl.Merge(nameVars(g), tmpl.Vars{"propertyFields": strings.Join(fields, "\n")})
	return fsgen.Generate(demoDir(g), "create.tsx", render("demo_create", v), "gen_create_demo_component")
}

func genSimpleDemo(file, name, caller string) func(genfile.Generator) (string, error) {
	return func(g genfile.Generator) (string, error) {
		return fsgen.Generate(demoDir(g), file, render(name, nameVars(g)), caller)
	}
}

// GenDemoComponents ports demo_components/index.ts.
func GenDemoComponents(g genfile.Generator, types genfile.Types) error {
	return cmdutil.Parallel(
		func() (string, error) { return genCreateDemo(g, types) },
		func() (string, error) { return genSimpleDemo("list.tsx", "demo_list", "gen_list_demo_component")(g) },
		func() (string, error) { return genSimpleDemo("show.tsx", "demo_show", "gen_show_demo_component")(g) },
		func() (string, error) { return genSimpleDemo("index.tsx", "demo_full", "gen_full_demo_component")(g) },
	)
}
