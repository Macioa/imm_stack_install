package securegen

// Ports generators/secure_gen/gen_vault_entity.ts.

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

func schemaModule(g Generator) string { return g.App.AppNameCamel + ".Vault." + g.Generate.Schema }

// timestamp is new Date().toISOString() as YYYYMMDDHHMMSS (UTC).
func timestamp() string { return time.Now().UTC().Format("20060102150405") }

// exString quotes a value as an Elixir string literal, so genfile rule values never break out.
func exString(v any) string { return strings.ReplaceAll(jsString(v), "#{", `\#{`) }

func schema(g Generator) string {
	lines := []string{}
	for _, f := range g.Fields {
		lines = append(lines, "    field :"+f+", "+g.App.AppNameCamel+".Vault.Encrypted, redact: true")
	}
	return render("schema", tmpl.Vars{
		"schemaModule(generator)": schemaModule(g),
		"generate.databaseTable":  g.Generate.DatabaseTable,
		"fieldLines":              strings.Join(lines, "\n"),
	})
}

func migration(g Generator) string {
	adds := []string{}
	for _, f := range g.Fields {
		adds = append(adds, "      add :"+f+", :binary")
	}
	return render("migration", tmpl.Vars{
		"migrationModule":        g.Target.Db.Repo + ".Migrations.Create" + g.Name.PluralUpperCamel,
		"generate.databaseTable": g.Generate.DatabaseTable,
		"addLines":               strings.Join(adds, "\n"),
	})
}

var notFlag = regexp.MustCompile(`[^imsu]`)

// fieldValidation: the genfile's declarative rules, enforced again on the server.
func fieldValidation(field string, rule map[string]any) string {
	flags := notFlag.ReplaceAllString(str(rule["patternFlags"]), "")
	lengths := []string{}
	if isPositiveInt(rule["minLength"]) {
		f, _ := number(rule["minLength"])
		lengths = append(lengths, "min: "+jsNumber(f))
	}
	max := "65536"
	if isPositiveInt(rule["maxLength"]) {
		f, _ := number(rule["maxLength"])
		max = jsNumber(f)
	}
	lengths = append(lengths, "max: "+max)
	lines := []string{}
	if truthy(rule["required"]) {
		lines = append(lines, "|> validate_required([:"+field+"])")
	}
	lines = append(lines, "|> validate_length(:"+field+", "+strings.Join(lengths, ", ")+")")
	if truthy(rule["pattern"]) {
		msg := rule["errorMessage"]
		if !truthy(msg) {
			msg = "has invalid format"
		}
		lines = append(lines, "|> validate_format(:"+field+", Regex.compile!("+exString(rule["pattern"])+", "+exString(flags)+"), message: "+exString(msg)+")")
	}
	return render("field_validation", tmpl.Vars{"field": field, "lines": strings.Join(lines, "\n    ")})
}

// ruleMap is a field's rule as a map, for lookups.
func (g Generator) ruleMap(field string) map[string]any {
	out := map[string]any{}
	for _, e := range g.rule(field) {
		out[e.K] = e.V
	}
	return out
}

func context(g Generator) string {
	set, validations := []string{}, []string{}
	for _, f := range g.Fields {
		set = append(set, f+": not is_nil(s."+f+")")
		validations = append(validations, fieldValidation(f, g.ruleMap(f)))
	}
	return render("context", tmpl.Merge(appVars(g.App), tmpl.Vars{
		"contextModule(generator)": contextModule(g),
		"name.pluralSnake":         g.Name.PluralSnake,
		"name.singleSnake":         g.Name.SingleSnake,
		"target.Db.Repo":           g.Target.Db.Repo,
		"Schema":                   schemaModule(g),
		"fields.join(\" \")":       strings.Join(g.Fields, " "),
		"setLine":                  strings.Join(set, ", "),
		"validations":              strings.Join(validations, "\n\n"),
	}))
}

// sampleValue: a field the tests can fill without knowing its pattern, and a value its length
// rules accept ("" when every field has a pattern).
func sampleValue(g Generator) (string, string) {
	field := g.Fields[0]
	for _, f := range g.Fields {
		if !truthy(g.ruleMap(f)["pattern"]) {
			field = f
			break
		}
	}
	rule := g.ruleMap(field)
	if truthy(rule["pattern"]) {
		return field, ""
	}
	n := 1.0
	if truthy(rule["minLength"]) {
		if f, ok := number(rule["minLength"]); ok {
			n = f
		}
	}
	return field, strings.Repeat("7", int(math.Max(math.Floor(n), 1)))
}

func contextTest(g Generator) string {
	field, sample := sampleValue(g)
	alias, test := "", ""
	if sample != "" {
		alias = "  alias " + g.Target.Db.Repo + ", as: Repo\n"
		test = render("context_test_sample", tmpl.Vars{
			"field": field, "sample": sample, "generator.generate.databaseTable": g.Generate.DatabaseTable,
		})
	}
	return render("context_test", tmpl.Merge(appVars(g.App), tmpl.Vars{
		"contextModule(generator)": contextModule(g),
		"field":                    field,
		"sampleAlias":              alias,
		"sampleTest":               test,
	}))
}

func migrationExists(dir, table string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), "_create_"+table+".exs") {
			return true
		}
	}
	return false
}

// GenVaultEntity writes the kind's schema, context, migration (once per table) and context test.
func GenVaultEntity(g Generator) error {
	a, caller, snake := g.App, "gen_vault_entity", g.Name.SingleSnake
	steps := []func() error{
		func() error {
			_, err := fsgen.Generate(filepath.Join(vaultDir(a), "schemas"), snake+".ex", schema(g), caller)
			return err
		},
		func() error { _, err := fsgen.Generate(kindsDir(a), snake+".ex", context(g), caller); return err },
		func() error {
			if migrationExists(g.Target.MigrationDir, g.Generate.DatabaseTable) {
				return nil
			}
			_, err := fsgen.Generate(g.Target.MigrationDir, timestamp()+"_create_"+g.Generate.DatabaseTable+".exs", migration(g), caller)
			return err
		},
		func() error {
			if !g.Generate.Test {
				return nil
			}
			_, err := fsgen.GenerateOnce(vaultTestDir(a), snake+"_vault_test.exs", contextTest(g), caller)
			return err
		},
	}
	return sequence(steps)
}
