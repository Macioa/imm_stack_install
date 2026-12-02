package phoenix

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/mark"
	"github.com/Macioa/imm_stack_install/internal/run"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// routeData is route_data: show, index, create, update, delete (each in file order).
var routeData = []string{
	"r_show_route_0", "r_show_route_1",
	"r_index_route_0", "r_index_route_1",
	"r_create_route_0", "r_create_route_1",
	"r_update_route_0", "r_update_route_1",
	"r_delete_route_0", "r_delete_route_1",
}

func genRoutes(requested []string, dict tmpl.Vars) string {
	computed := map[string]string{}
	for _, r := range routeData {
		def := render(r, dict)
		computed[mark.Header(def)] = def
	}
	out := []string{}
	for _, h := range requested {
		route, ok := computed[h]
		if !ok {
			route = render("r_custom_0", tmpl.Vars{"header": h})
		}
		out = append(out, mark.Mark(route, dict["genName"], "CONTROLLER", "EX"))
	}
	return strings.Join(out, "\n\n")
}

var underscoreRe = regexp.MustCompile(`([a-z0-9])([A-Z])`)

func underscore(s string) string {
	return strings.ToLower(underscoreRe.ReplaceAllString(s, "${1}_${2}"))
}

// GenPhxController ports gen_phx_controller/index.ts.
func GenPhxController(g genfile.Generator) (string, error) {
	n, a := g.Name, g.App
	c := g.Generate.HttpController
	dict := tmpl.Vars{
		"camelName":       n.SingleUpperCamel,
		"genName":         n.SingleSnake,
		"context":         g.Generate.Context.Name,
		"pluralNameSnake": n.PluralSnake,
		"AppNameCamel":    a.AppNameCamel,
		"camelUpperName":  n.SingleUpperCamel,
	}
	vars := tmpl.Merge(dict, tmpl.Vars{
		"name":                                 c.Name,
		"contextName":                          g.Generate.Context.Name,
		"gen_routes(routes, route_data, dict)": genRoutes(c.Routes, dict),
	})
	return fsgen.Generate(filepath.Join(a.WebDir, "/lib/"+a.AppNameSnake+"_web/controllers/"), underscore(c.Name)+".ex",
		render("controller", vars), "gen_phx_controller")
}

// GenJsonHandler ports gen_json_handler.ts.
func GenJsonHandler(g genfile.Generator, types genfile.Types) (string, error) {
	if g.Generate.HttpController == nil {
		return "", nil
	}
	n, a := g.Name, g.App
	var src []genfile.Field
	if t := firstType(types, "ImmutableGlobal", "Schema"); t != nil {
		src = t.EX
	}
	keys := []string{}
	for _, f := range src {
		keys = append(keys, f.Key+": Map.get("+n.SingleSnake+", :"+f.Key+")")
	}
	content := render("json_handler", tmpl.Merge(tmpl.FromNames(n), tmpl.Vars{
		"AppNameCamel": a.AppNameCamel,
		"renderKeys":   strings.Join(keys, ",\n      "),
	}))
	return fsgen.Generate(filepath.Join(a.WebDir, "lib/"+a.AppNameSnake+"_web/controllers"), n.SingleSnake+"_json.ex",
		mark.Mark(content, n.SingleSnake, "JSON_HANDLER", "EX"), "gen_json_handler")
}

func firstType(t genfile.Types, keys ...string) *genfile.TypeDict {
	for _, k := range keys {
		if v := t[k]; v != nil {
			return v
		}
	}
	return nil
}

// InjectRouter ports inject_router.ts: adds resource routes once.
func InjectRouter(g genfile.Generator) (string, error) {
	resource := g.Name.SingleSnake
	controller := g.Generate.HttpController.Name
	file := filepath.Join(g.App.WebDir, "lib/"+g.App.AppNameSnake+"_web/router.ex")
	apiPipe := fsgen.MustRe(`pipe_through[\s\(]{1,3}:api\){0,1}`, "")
	routed := fsgen.MustRe(`resources[\s(]+"/`+regexp.QuoteMeta(resource)+`",\s*`+regexp.QuoteMeta(controller)+`\b`, "")
	routes := "\nresources \"/" + resource + "\", " + controller +
		"\nput \"/" + resource + "\", " + controller + ", :update" +
		"\ndelete \"/" + resource + "\", " + controller + ", :delete"
	return fsgen.Inject(file, []fsgen.Injection{{Kind: fsgen.Replace, Fn: func(content string) string {
		if ok, _ := routed.MatchString(content); ok {
			return content
		}
		out, _ := apiPipe.Replace(content, "$0"+strings.ReplaceAll(routes, "$", "$$"), -1, 1)
		return out
	}}}, fsgen.InjectOpts{Caller: "inject_router"})
}

// MarkSchema ports mark_schema.ts: wraps the whole schema file in SCHEMA tags.
func MarkSchema(g genfile.Generator) (string, error) {
	file := filepath.Join(g.App.LibDir, "lib/"+g.App.AppNameSnake+"/"+g.Name.SingleSnake+".ex")
	return fsgen.Inject(file, []fsgen.Injection{{Kind: fsgen.Replace, Fn: func(s string) string {
		// inject_file calls a function injection with the whole file, not as a regex replacer
		return mark.Mark(s, "", "SCHEMA", "EX")
	}}}, fsgen.InjectOpts{Caller: "mark_schema"})
}

func schemaFile(g genfile.Generator) string {
	return filepath.Join(g.App.LibDir, "lib/"+g.App.AppNameSnake+"/"+underscore(g.Generate.Schema)+".ex")
}

// SchemaExists ports schema_exists.
func SchemaExists(g genfile.Generator) bool { _, err := os.Stat(schemaFile(g)); return err == nil }

// GenSchema ports gen_schema: mix phx.gen.schema unless the schema is kept.
func GenSchema(g genfile.Generator, types genfile.Types) (string, error) {
	if SchemaExists(g) {
		logx.Log(2, "YELLOW", "Schema "+g.Generate.Schema+" already exists, keeping it and its migration. Add a migration for any field changes.")
		return "", nil
	}
	var src []genfile.Field
	if t := firstType(types, "Schema", "ImmutableGlobal"); t != nil {
		src = t.EX
	}
	cmd := "cd apps/" + filepath.Base(g.App.WebDir) + " && mix phx.gen.schema " + g.Generate.Schema + " " + g.Generate.DatabaseTable
	for _, f := range src {
		cmd += " " + f.Key + ":" + f.Value
	}
	cmd += " --no-prompts"
	logx.Log(2, "BLUE", "Generating Phoenix Schema and Migrations for "+g.Generate.Schema)
	return run.Shell(g.App.UmbrellaDir, cmd, run.Opts{Caller: "gen_schema"})
}
