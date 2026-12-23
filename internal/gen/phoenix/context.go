// Package phoenix ports generators/gen_phoenix and injectors/gen_phoenix.
package phoenix

import (
	"embed"
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/db"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/mark"
	"github.com/Macioa/imm_stack_install/internal/names"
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

// api is one ImmAPI: its id and the template that defines it.
type api struct{ id, def, comment string }

// group is one gen_*_apis function. main is the comment_main template ("" for list, which
// pairs each comment with its definition instead).
type group struct {
	main string
	apis []api
}

var contextGroups = []group{
	{"create_0", []api{{"create_many", "create_3", "create_1"}, {"create_single", "create_4", "create_2"}}},
	{"delete_0", []api{{"delete_many", "delete_3", "delete_1"}, {"delete_single", "delete_4", "delete_2"}, {"delete_single_by_id", "delete_5", "delete_2"}}},
	{"get_0", []api{{"get_many", "get_3", "get_1"}, {"get_single", "get_4", "get_2"}, {"get_single_by_id", "get_5", "get_2"}}},
	{"", []api{{"list_standard", "list_1", "list_0"}, {"list_dynamic", "list_3", "list_2"}}},
	{"update_0", []api{{"update_many", "update_3", "update_1"}, {"update_single", "update_4", "update_2"}}},
}

// requestedApis ports requested_apis (gen_phx_context/requested_apis.ts): the APIs a genfile asks
// for, in group order, and the headers asked for that none of them has.
func requestedApis(available []api, requested []string, dict tmpl.Vars) ([]api, []string) {
	matched := []api{}
	headers := []string{}
	for _, a := range available {
		h := mark.Header(render(a.def, dict))
		if contains(requested, h) {
			matched = append(matched, a)
			headers = append(headers, h)
		}
	}
	remaining := []string{}
	for _, r := range requested {
		if !contains(headers, r) {
			remaining = append(remaining, r)
		}
	}
	return matched, remaining
}

// genGroup ports gen_<x>_apis: requested defs in group order, then what is left.
func genGroup(g group, requested []string, dict tmpl.Vars) (string, []string) {
	matched, remaining := requestedApis(g.apis, requested, dict)
	if g.main == "" {
		parts := []string{}
		for _, a := range matched {
			parts = append(parts, render(a.comment, dict)+"\n"+render(a.def, dict))
		}
		return strings.Join(parts, "\n"), remaining
	}
	examples, defs := []string{}, []string{}
	for _, a := range matched {
		examples = append(examples, render(a.comment, dict))
		defs = append(defs, render(a.def, dict))
	}
	main := render(g.main, tmpl.Merge(dict, tmpl.Vars{"examples": strings.Join(examples, "\n")}))
	return main + "\n" + strings.Join(defs, "\n"), remaining
}

// genApis ports gen_apis in gen_phx_context/index.ts.
func genApis(requested []string, dict tmpl.Vars) string {
	computed := ""
	remaining := requested
	for _, g := range contextGroups {
		var result string
		result, remaining = genGroup(g, remaining, dict)
		computed += mark.Mark(result, dict["genCamelName"], "CONTEXT", "EX")
	}
	custom := []string{}
	for _, r := range remaining {
		custom = append(custom, mark.Mark(render("custom_0", tmpl.Vars{"header": r}), dict["genCamelName"], "CONTEXT", "EX"))
	}
	return computed + "\n" + strings.Join(custom, "\n")
}

func contextDict(g genfile.Generator) tmpl.Vars {
	n := g.Name
	camel := g.Generate.Context.Name
	live := ""
	if g.Generate.Live != nil {
		live = "true"
	}
	dict := tmpl.Vars{
		"camelName":       camel,
		"genName":         n.SingleSnake,
		"context":         camel,
		"pluralNameSnake": n.PluralSnake,
		"pluralNameCamel": n.PluralUpperCamel,
		"AppNameCamel":    g.App.AppNameCamel,
		"genCamelName":    n.SingleUpperCamel,
		"live":            live,
	}
	// The ${broadcast(...)} and ${live_pubsub(dict)} expressions the templates hold
	return tmpl.Merge(dict, liveVars(dict), tmpl.Vars{"live_pubsub(dict)": livePubsub(dict)})
}

// GenPhxContext ports gen_phx_context.
func GenPhxContext(g genfile.Generator) (string, error) {
	dict := contextDict(g)
	vars := tmpl.Merge(dict, tmpl.Vars{
		"genPluralSnake":               g.Name.PluralSnake,
		"repoAlias":                    repoAlias(g.Target.Db),
		"gen_apis(apiFunctions, dict)": genApis(g.Generate.Context.ApiFunctions, dict),
	})
	return fsgen.Generate(filepath.Join(g.App.LibDir, "/lib/"), names.CamelToSnake(g.Generate.Context.Name)+".ex",
		render("context", vars), "gen_phx_context")
}

func repoAlias(d db.Names) string {
	if d.Main {
		return "alias " + d.Repo
	}
	return "alias " + d.Repo + ", as: Repo"
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
