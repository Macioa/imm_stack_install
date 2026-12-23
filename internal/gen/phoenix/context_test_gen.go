package phoenix

import (
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/mark"
	"github.com/Macioa/imm_stack_install/internal/names"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// testApi: header is a template name, or "" to compute it from the definition.
type testApi struct{ def, header string }

var testGroups = [][]testApi{
	{{"t_create_0", ""}, {"t_create_1", "t_create_3"}}, // create_many header is a literal in TS
	{{"t_get_0", "t_get_3"}, {"t_get_1", "t_get_4"}, {"t_get_2", "t_get_5"}},
	{{"t_delete_0", ""}, {"t_delete_1", "t_delete_3"}, {"t_delete_2", "t_delete_4"}},
	{{"t_list_0", "t_list_2"}, {"t_list_1", "t_list_3"}},
	{{"t_update_0", "t_update_2"}, {"t_update_1", "t_update_3"}},
}

// create_many_test's header is the inline literal `create_${genLowerSnake}(attrs) when is_list(attrs)`.
func testHeader(a testApi, dict tmpl.Vars) string {
	switch {
	case a.def == "t_create_0":
		return "create_" + dict["genLowerSnake"] + "(attrs) when is_list(attrs)"
	case a.header == "":
		return mark.Header(render(a.def, dict))
	default:
		return render(a.header, dict)
	}
}

func genApiTests(requested []string, dict tmpl.Vars, entity string) string {
	computed := ""
	remaining := requested
	for _, g := range testGroups {
		defs, headers := []string{}, []string{}
		for _, a := range g {
			h := testHeader(a, dict)
			if contains(remaining, h) {
				defs = append(defs, render(a.def, dict))
				headers = append(headers, h)
			}
		}
		next := []string{}
		for _, r := range remaining {
			if !contains(headers, r) {
				next = append(next, r)
			}
		}
		remaining = next
		computed += mark.Mark(strings.Join(defs, "\n"), entity, "CONTEXT", "EX")
	}
	custom := []string{}
	for _, r := range remaining {
		custom = append(custom, mark.Mark(render("t_custom_0", tmpl.Vars{"header": r}), entity, "CONTEXT", "EX"))
	}
	return computed + "\n" + strings.Join(custom, "\n")
}

// GenPhxContextTest ports gen_phx_context/test/index.ts.
func GenPhxContextTest(g genfile.Generator, types genfile.Types) (string, error) {
	n := g.Name
	camel := g.Generate.Context.Name
	fields := testFields(types)
	filterQuery, filterResult := "%{}", ""
	if f, v, ok := filterField(fields); ok {
		filterQuery = `%{"` + f + `" => "` + v + `"}`
		filterResult = `"` + f + `" => "= ` + v + `",`
	}
	dict := tmpl.Vars{
		"filterQuery":         filterQuery,
		"filterResult":        filterResult,
		"updateAssertions":    updateAssertions(fields, "new_"+n.SingleSnake),
		"invalidAttrs":        invalidAttrs(fields),
		"camelName":           camel,
		"genLowerSnake":       n.SingleSnake,
		"genUpperCamel":       n.SingleUpperCamel,
		"genLowerSnakePlural": n.PluralSnake,
	}
	// An entity whose rows are valid without any field has no invalidAttrs, so no partial success
	dict[`invalidAttrs ? partial_success_test(dict) : ""`] = ""
	if dict["invalidAttrs"] != "" {
		dict[`invalidAttrs ? partial_success_test(dict) : ""`] = render("t_create_partial", dict)
	}
	vars := tmpl.Merge(dict, tmpl.Vars{
		"AppNameCamel":                             g.App.AppNameCamel,
		"genCamelName":                             n.SingleUpperCamel,
		"module_attrs(fields)":                     moduleAttrs(fields),
		"gen_api_tests(apiFunctions, dict)":        genApiTests(g.Generate.Context.ApiFunctions, dict, dict["genCamelName"]), // not in the test dict, so the TS marks with "",
		`tenant ? tenant_setup(AppNameCamel) : ""`: "",
		`tenant ? tenant_tests(tenantNames) : ""`:  "",
	})
	if g.Tenant {
		// A tenant entity's tests run in an account; they use the repo directly, so they hold
		// whichever context functions the genfile asks for
		vars[`tenant ? tenant_setup(AppNameCamel) : ""`] = render("t_tenant_setup", tmpl.Vars{"AppNameCamel": g.App.AppNameCamel})
		vars[`tenant ? tenant_tests(tenantNames) : ""`] = render("t_tenant_tests", tmpl.Vars{
			"AppNameCamel": g.App.AppNameCamel, "schema": n.SingleUpperCamel, "one": n.SingleSnake, "many": n.PluralSnake,
		})
	}
	return fsgen.Generate(filepath.Join(g.App.LibDir, "/test/"), names.CamelToSnake(camel)+"_test.exs",
		render("t_index_4", vars), "gen_phx_contex_test")
}

// testFields: (Schema || ImmutableGlobal || DatabaseTable).ex
func testFields(t genfile.Types) []genfile.Field {
	for _, k := range []string{"Schema", "ImmutableGlobal", "DatabaseTable"} {
		if v := t[k]; v != nil {
			return v.EX
		}
	}
	return nil
}

var uuids = [2]string{`"6f1d1b8e-2c1a-4b6e-9a3f-1d2c3b4a5e01"`, `"6f1d1b8e-2c1a-4b6e-9a3f-1d2c3b4a5e02"`}

// literals ports attrs.ts literals: [valid, update] Elixir literals for a field type.
func literals(t string) [2]string {
	// A list of the inner type's literals: array<integer> -> [1], [2]
	if inner := genfile.ArrayInner(t); inner != "" {
		l := literals(inner)
		return [2]string{"[" + l[0] + "]", "[" + l[1] + "]"}
	}
	switch t {
	case "integer", "id":
		return [2]string{"1", "2"}
	case "float":
		return [2]string{"1.0", "2.0"}
	case "decimal":
		return [2]string{`Decimal.new("1.5")`, `Decimal.new("2.5")`}
	case "boolean":
		return [2]string{"true", "false"}
	case "date":
		return [2]string{"~D[2024-01-01]", "~D[2024-01-02]"}
	case "time":
		return [2]string{"~T[10:00:00]", "~T[11:00:00]"}
	case "naive_datetime":
		return [2]string{"~N[2024-01-01 10:00:00]", "~N[2024-01-02 10:00:00]"}
	case "utc_datetime":
		return [2]string{"~U[2024-01-01 10:00:00Z]", "~U[2024-01-02 10:00:00Z]"}
	case "map", "json":
		return [2]string{`%{"key" => "1"}`, `%{"key" => "2"}`}
	case "uuid", "binary_id":
		return uuids
	default:
		return [2]string{`"1"`, `"2"`}
	}
}

func attrsMap(fields []genfile.Field, index int) string {
	parts := []string{}
	for _, f := range fields {
		parts = append(parts, f.Key+": "+literals(f.Value)[index])
	}
	return "%{" + strings.Join(parts, ", ") + "}"
}

// invalidAttrs ports invalid_attrs: the attrs without the last field a row needs, or "" when
// every row is valid without any field.
func invalidAttrs(fields []genfile.Field) string {
	dropped := -1
	for i, f := range fields {
		if invalidWhenMissing(f.Value) {
			dropped = i
		}
	}
	if dropped < 0 {
		return ""
	}
	kept := append(append([]genfile.Field{}, fields[:dropped]...), fields[dropped+1:]...)
	return attrsMap(kept, 0)
}

// filterField: the first integer or string field, with its valid literal unquoted for strings.
func filterField(fields []genfile.Field) (string, string, bool) {
	for _, f := range fields {
		switch f.Value {
		case "integer":
			return f.Key, literals(f.Value)[0], true
		case "string":
			return f.Key, strings.ReplaceAll(literals(f.Value)[0], `"`, ""), true
		}
	}
	return "", "", false
}

func updateAssertions(fields []genfile.Field, entity string) string {
	lines := []string{}
	for _, f := range fields {
		if f.Value == "decimal" {
			lines = append(lines, "    assert Decimal.equal?("+entity+"."+f.Key+", @update_attrs."+f.Key+")")
			continue
		}
		lines = append(lines, "    assert "+entity+"."+f.Key+" == @update_attrs."+f.Key)
	}
	return strings.Join(lines, "\n")
}

func moduleAttrs(fields []genfile.Field) string {
	invalid := invalidAttrs(fields)
	if invalid != "" {
		invalid = "\n  @invalid_attrs " + invalid
	}
	return "\n  @valid_attrs " + attrsMap(fields, 0) + "\n  @update_attrs " + attrsMap(fields, 1) + invalid
}
