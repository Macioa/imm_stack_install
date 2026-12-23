package react

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// fieldInput ports FieldInput: the form control for one field and how its value is converted.
type fieldInput struct{ tag, typ, kind, step string }

var numeric = []string{"integer", "id", "float", "decimal"}

// inputForExType ports inputForExType: the input for an Elixir type.
func inputForExType(exType string) fieldInput {
	if inner := genfile.ArrayInner(exType); inner != "" {
		if slices.Contains(numeric, inner) {
			return fieldInput{"input", "text", "number_list", ""}
		}
		return fieldInput{"input", "text", "list", ""}
	}
	switch exType {
	case "integer", "id":
		return fieldInput{"input", "number", "number", "1"}
	case "float", "decimal":
		return fieldInput{"input", "number", "number", "any"}
	case "boolean":
		return fieldInput{"input", "checkbox", "boolean", ""}
	case "date":
		return fieldInput{"input", "date", "text", ""}
	case "time":
		return fieldInput{"input", "time", "time", "1"}
	case "naive_datetime", "utc_datetime":
		return fieldInput{"input", "datetime-local", "datetime", "1"}
	case "map", "json":
		return fieldInput{"textarea", "", "json", ""}
	case "text", "embedded":
		return fieldInput{"textarea", "", "text", ""}
	}
	return fieldInput{"input", "text", "text", ""}
}

// inputAttrs ports inputAttrs.
func inputAttrs(name string, in fieldInput) string {
	typeAttr, stepAttr := "", ""
	if in.tag == "input" {
		typeAttr = "\n        type=\"" + in.typ + "\""
	}
	if in.step != "" {
		stepAttr = "\n        step=\"" + in.step + "\""
	}
	valueAttr := "value={String(fields." + name + " ?? \"\")}"
	if in.typ == "checkbox" {
		valueAttr = "checked={!!fields." + name + "}"
	}
	return typeAttr + stepAttr + "\n        " + valueAttr
}

func demoDir(g genfile.Generator) string {
	return filepath.Join(g.App.LibDir, "lib/typescript/components/"+g.Name.SingleLowerCamel+"/")
}

func genCreateDemo(g genfile.Generator, types genfile.Types) (string, error) {
	fields, kinds := []string{}, []string{}
	for _, f := range typeEX(types, "TsType", "ImmutableGlobal") {
		in := inputForExType(f.Value)
		fields = append(fields, render("demo_create_field", tmpl.Vars{
			"name": f.Key, "singleLowerCamel": g.Name.SingleLowerCamel,
			"input.tag": in.tag, "inputAttrs(name, input)": inputAttrs(f.Key, in),
		}))
		kinds = append(kinds, "  "+f.Key+": \""+in.kind+"\",")
	}
	v := tmpl.Merge(nameVars(g), tmpl.Vars{"propertyFields": strings.Join(fields, "\n"), "kinds": strings.Join(kinds, "\n")})
	return fsgen.Generate(demoDir(g), "create.tsx", render("demo_create", v), "gen_create_demo_component")
}

func genSimpleDemo(file, name, caller string) func(genfile.Generator) (string, error) {
	return func(g genfile.Generator) (string, error) {
		return fsgen.Generate(demoDir(g), file, render(name, nameVars(g)), caller)
	}
}

// liveRest is each `${rest ? ... : ""}` of the live demo page, by its placeholder in demo_full_live.tmpl.
var liveRest = map[string]string{
	"rest_react":         `React, `,
	"rest_req_import":    "import { create${singleUpperCamel}, delete${singleUpperCamel} } from \"../../requests/${singleUpperCamel}\";\n",
	"rest_create_import": "import { Create${singleUpperCamel} } from \"./create\";\n",
	"rest_run_import":    "import { preventDefault, useRequestError } from \"../../utils/run\";\n",
	"rest_handlers": `,
    [error, run] = useRequestError(),
    onCreate = (
      e: React.FormEvent<HTMLFormElement>,
      f: ${singleUpperCamel}T | null,
      d: Dispatch,
    ) => {
      preventDefault(e);
      if (f) run(create${singleUpperCamel}(f, d));
    },
    onDelete = useCallback(
      ({ id }: ${singleUpperCamel}T) => run(delete${singleUpperCamel}(String(id), dispatch)),
      [dispatch, run],
    )`,
	"rest_create": `<Create${singleUpperCamel} onSubmit={onCreate} />`,
	"rest_error":  `{error && <p className="error-text">{error}</p>}`,
	"rest_delete": `
          onDelete={onDelete}`,
}

// genFullDemo ports gen_full_demo_component.ts: with liveRequests the page reads the live stream.
func genFullDemo(g genfile.Generator) (string, error) {
	if g.Generate.LiveRequests == nil {
		return genSimpleDemo("index.tsx", "demo_full", "gen_full_demo_component")(g)
	}
	rest := g.Generate.Requests != nil
	hook := g.Generate.LiveRequests.Name
	if hook == "" {
		hook = "use" + g.Name.SingleUpperCamel + "Live"
	}
	v := tmpl.Merge(nameVars(g), tmpl.Vars{"hook": hook, "rest_desc": "list and show"})
	if rest {
		v["rest_desc"] = "create, list, show and delete"
	}
	for k, text := range liveRest {
		v[k] = ""
		if rest {
			v[k] = tmpl.Must(text, v)
		}
	}
	return fsgen.Generate(demoDir(g), "index.tsx", render("demo_full_live", v), "gen_full_demo_component")
}

// GenDemoComponents ports demo_components/index.ts.
func GenDemoComponents(g genfile.Generator, types genfile.Types) error {
	return cmdutil.Parallel(
		func() (string, error) { return genCreateDemo(g, types) },
		func() (string, error) { return genSimpleDemo("list.tsx", "demo_list", "gen_list_demo_component")(g) },
		func() (string, error) { return genSimpleDemo("show.tsx", "demo_show", "gen_show_demo_component")(g) },
		func() (string, error) { return genFullDemo(g) },
	)
}
