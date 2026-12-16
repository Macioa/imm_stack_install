package securegen

// Ports generators/secure_gen/gen_vault_react.ts, with generators/gen_react/api_request_base.ts.

import (
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

func tsDir(g Generator) string { return filepath.Join(g.App.LibDir, "lib", "typescript") }

func componentName(g Generator) string {
	if g.Generate.Component != "" {
		return g.Generate.Component
	}
	return g.Name.SingleUpperCamel + "VaultPanel"
}

// apiRequestBase ports apiRequestBase(api, { indexPath }): imports, constants and the base option.
func apiRequestBase(api, indexPath string) (string, string, string) {
	importLine := func(more ...string) string {
		return `import { ` + strings.Join(append([]string{"Request"}, more...), ", ") + ` } from "` + indexPath + `";`
	}
	if api == "web" {
		return importLine(), "", ""
	}
	envKey := "VITE_UI_" + strings.ToUpper(api) + "_URL"
	constants := "\nconst apiUrl = (import.meta as any).env[\"" + envKey + "\"];\nconst baseUrl = apiUrl ? `${withSlash(apiUrl)}api/` : undefined;\n"
	return importLine("withSlash"), constants, "baseUrl, "
}

func requests(g Generator) string {
	imports, constants, base := apiRequestBase(g.Target.Api, "../index")
	union := []string{}
	for _, f := range g.Fields {
		union = append(union, `"`+f+`"`)
	}
	n := g.Name
	return render("requests", tmpl.Vars{
		"singleUpperCamel":                 n.SingleUpperCamel,
		"singleLowerCamel":                 n.SingleLowerCamel,
		"pluralUpperCamel":                 n.PluralUpperCamel,
		"name.singleSnake":                 n.SingleSnake,
		"imports":                          strings.TrimRight(imports+"\n"+constants, " \t\n\r"),
		"base":                             base,
		"path":                             strings.TrimPrefix(kindPath(g), "/"),
		"fieldUnion":                       strings.Join(union, " | "),
		"JSON.stringify(generator.fields)": jsArray(g.Fields),
	})
}

func panel(g Generator) string {
	n := g.Name
	return render("panel", tmpl.Vars{
		"component":                           componentName(g),
		"name.pluralSnake":                    n.PluralSnake,
		"pluralUpperCamel":                    n.PluralUpperCamel,
		"singleUpperCamel":                    n.SingleUpperCamel,
		"singleLowerCamel":                    n.SingleLowerCamel,
		"singleSnake":                         n.SingleSnake,
		"JSON.stringify(validation, null, 2)": jsPretty(g.Validation),
		`name.singleSnake.replace(/_/g, " ")`: strings.ReplaceAll(n.SingleSnake, "_", " "),
	})
}

// GenVaultReact writes the shared vault components and requests, and the kind's requests and panel.
func GenVaultReact(g Generator) error {
	dir, caller := tsDir(g), "gen_vault_react"
	components, requestsDir := filepath.Join(dir, "components", "vault"), filepath.Join(dir, "requests", "vault")
	gen := func(d, name, content string) func() error {
		return func() error { _, err := fsgen.Generate(d, name, content, caller); return err }
	}
	once := func(d, name, content string) func() error {
		return func() error { _, err := fsgen.GenerateOnce(d, name, content, caller); return err }
	}
	none := tmpl.Vars{}
	return sequence([]func() error{
		gen(components, "secure-vault-field.ts", render("host_element", none)),
		gen(components, "VaultField.tsx", render("vault_field", tmpl.Vars{"VAULT_DEV_ORIGIN": vaultDevOrigin})),
		gen(components, "StepUp.tsx", render("step_up_component", none)),
		gen(requestsDir, "step_up.ts", render("step_up_requests", none)),
		once(components, "vault.css", render("vault_css", none)+render("panel_css", none)),
		gen(requestsDir, g.Name.SingleSnake+".ts", requests(g)),
		once(components, componentName(g)+".tsx", panel(g)),
	})
}
