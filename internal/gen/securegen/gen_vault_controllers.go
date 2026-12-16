package securegen

// Ports generators/secure_gen/gen_vault_controllers.ts.

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// authWeb is AUTH_API.ApiNameCamel (generators/add_payments/payments_app_data.ts).
const authWeb = "AuthWeb"

func webModule(g Generator) string { return g.App.AppNameCamel + "Web" }

func webLibDir(g Generator) string {
	return filepath.Join(g.App.AppDir, g.App.AppNameSnake+"_web", "lib", g.App.AppNameSnake+"_web")
}

func webTestDir(g Generator) string {
	return filepath.Join(g.App.AppDir, g.App.AppNameSnake+"_web", "test", g.App.AppNameSnake+"_web")
}

func sessionID(auth string) string { return render("session_id", tmpl.Vars{"auth": auth}) }

var plainAtom = regexp.MustCompile(`^[a-z_][a-zA-Z0-9_]*$`)

// accessAtom ports access_atom (gen_phx_controller): quoted when not a plain identifier.
func accessAtom(tag string) string {
	if plainAtom.MatchString(tag) {
		return ":" + tag
	}
	return ":" + jsString(tag)
}

// authPlug ports auth_plug (generators/gen_phoenix/gen_phx_controller) at the ported commit.
func authPlug(tags []string) string {
	if len(tags) == 0 {
		return ""
	}
	atoms := []string{}
	for _, t := range tags {
		atoms = append(atoms, accessAtom(t))
	}
	return "plug " + authWeb + ".Plugs.RequireAccess, [" + strings.Join(atoms, ", ") + "]\n\n@doc false\ndef __auth_tags__, do: " + jsArray(tags) + "\n"
}

func jsArray(list []string) string {
	parts := []string{}
	for _, s := range list {
		parts = append(parts, jsString(s))
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func kindController(g Generator) string {
	return render("kind_controller", tmpl.Merge(appVars(g.App), tmpl.Vars{
		"target.WebModule":                  g.Target.WebModule,
		"generate.http_controller":          g.Generate.HttpController,
		"name.pluralSnake":                  g.Name.PluralSnake,
		"name.singleSnake":                  g.Name.SingleSnake,
		"contextModule(generator)":          contextModule(g),
		"auth_plug(auth_tags)":              authPlug(g.AuthTags),
		"session_id(AUTH_API.ApiNameCamel)": sessionID(authWeb),
	}))
}

func ioController(g Generator) string {
	return render("io_controller", tmpl.Merge(appVars(g.App), tmpl.Vars{"webModule(generator)": webModule(g)}))
}

func ioControllerTest(g Generator) string {
	field, sample := sampleValue(g)
	patterned := ""
	for _, f := range g.Fields {
		if truthy(g.ruleMap(f)["pattern"]) {
			patterned = f
			break
		}
	}
	sampleTest, patternedTest := "", ""
	if sample != "" {
		sampleTest = render("io_controller_test_sample", tmpl.Vars{"field": field, "sample": sample})
	}
	if patterned != "" {
		patternedTest = render("io_controller_test_patterned", tmpl.Vars{"patterned": patterned})
	}
	return render("io_controller_test", tmpl.Merge(appVars(g.App), tmpl.Vars{
		"webModule(generator)":            webModule(g),
		"generator.name.singleUpperCamel": g.Name.SingleUpperCamel,
		"contextModule(generator)":        contextModule(g),
		"field":                           field,
		"sampleTest":                      sampleTest,
		"patternedTest":                   patternedTest,
	}))
}

func stepUpController(g Generator) string {
	return render("step_up_controller", tmpl.Merge(appVars(g.App), tmpl.Vars{
		"webModule(generator)": webModule(g),
		"auth":                 authWeb,
		"session_id(auth)":     sessionID(authWeb),
	}))
}

var camelBoundary = regexp.MustCompile(`([a-z0-9])([A-Z])`)

// GenVaultControllers writes the kind's controller, the vault IO and step-up controllers and the IO test.
func GenVaultControllers(g Generator) error {
	caller := "gen_vault_controllers"
	snake := strings.ToLower(camelBoundary.ReplaceAllString(g.Generate.HttpController, "${1}_${2}"))
	controllers := filepath.Join(webLibDir(g), "controllers")
	steps := []func() error{
		func() error {
			_, err := fsgen.Generate(filepath.Join(g.Target.WebDir, "lib", g.Target.WebLib, "controllers"), snake+".ex", kindController(g), caller)
			return err
		},
		func() error {
			_, err := fsgen.Generate(controllers, "vault_io_controller.ex", ioController(g), caller)
			return err
		},
		func() error {
			_, err := fsgen.Generate(controllers, "vault_step_up_controller.ex", stepUpController(g), caller)
			return err
		},
		func() error {
			if !g.Generate.Test {
				return nil
			}
			_, err := fsgen.GenerateOnce(filepath.Join(webTestDir(g), "controllers"), "vault_io_"+g.Name.SingleSnake+"_test.exs", ioControllerTest(g), caller)
			return err
		},
	}
	return sequence(steps)
}
