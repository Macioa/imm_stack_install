package phoenix

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/genfile"
	"github.com/Macioa/imm_stack_install/internal/injshared"
	"github.com/Macioa/imm_stack_install/internal/mark"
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

// authDeclaration ports auth_declaration, the @auth every action declares: :public without an
// auth app, :user when signed in is enough, access: the genfile's auth_tags, owner: the selected
// account for a tenant entity.
func authDeclaration(hasAuth bool, tags []string, tenant bool) string {
	requirement := []string{}
	if len(tags) > 0 {
		atoms := make([]string, len(tags))
		for i, t := range tags {
			atoms[i] = accessAtom(t)
		}
		requirement = append(requirement, "access: ["+strings.Join(atoms, ", ")+"]")
	}
	if tenant {
		requirement = append(requirement, "owner: [account: :current]")
	}
	switch {
	case !hasAuth:
		return ":public"
	case len(requirement) == 0:
		return ":user"
	}
	return strings.Join(requirement, ", ")
}

// actionName ports action_name, a route header's action: "create(conn, post_list) when ..." -> "create".
func actionName(header string) string {
	return strings.TrimSpace(strings.Split(header, "(")[0])
}

// actionDeclaration ports action_declaration: the @spec and @auth an action declares once, above
// its first clause.
func actionDeclaration(action, auth string) string {
	return "@spec " + action + "(Plug.Conn.t(), map() | list()) :: action_result()\n@auth " + auth + "\n"
}

// declares ports declares: only an action's first clause declares it; routed_index is private, so
// it declares nothing.
func declares(headers []string, index int) bool {
	action := actionName(headers[index])
	if action == "routed_index" {
		return false
	}
	for i, h := range headers {
		if actionName(h) == action {
			return i == index
		}
	}
	return false
}

// leadingBlank is route.replace(/^\s*\n/, ""): the leading whitespace through its last newline.
var leadingBlank = regexp.MustCompile(`^\s*\n`)

func genRoutes(requested []string, dict tmpl.Vars, auth string) string {
	computed := map[string]string{}
	for _, r := range routeData {
		def := render(r, dict)
		computed[mark.Header(def)] = def
	}
	out := []string{}
	for i, h := range requested {
		route, ok := computed[h]
		if !ok {
			route = render("r_custom_0", tmpl.Vars{"header": h})
		}
		declaration := ""
		if declares(requested, i) {
			declaration = actionDeclaration(actionName(h), auth)
		}
		out = append(out, mark.Mark(declaration+leadingBlank.ReplaceAllString(route, ""), dict["genName"], "CONTROLLER", "EX"))
	}
	return strings.Join(out, "\n\n")
}

var underscoreRe = regexp.MustCompile(`([a-z0-9])([A-Z])`)

func underscore(s string) string {
	return strings.ToLower(underscoreRe.ReplaceAllString(s, "${1}_${2}"))
}

// GenPhxController ports gen_phx_controller/index.ts.
func GenPhxController(g genfile.Generator) (string, error) {
	n, a, t := g.Name, g.App, g.Target
	c := g.Generate.HttpController
	dict := tmpl.Vars{
		"camelName":       n.SingleUpperCamel,
		"genName":         n.SingleSnake,
		"context":         g.Generate.Context.Name,
		"pluralNameSnake": n.PluralSnake,
		"AppNameCamel":    a.AppNameCamel,
		"WebModule":       t.WebModule,
		"camelUpperName":  n.SingleUpperCamel,
	}
	auth := authDeclaration(appdata.HasAuthApp(a), c.AuthTags, g.Tenant)
	vars := tmpl.Merge(dict, tmpl.Vars{
		"pluralSnake":                          n.PluralSnake,
		"authPlug":                             authPlug(c.AuthTags),
		"name":                                 c.Name,
		"contextName":                          g.Generate.Context.Name,
		`action_declaration("index", auth)`:    actionDeclaration("index", auth),
		"gen_routes(routes, route_data, dict)": genRoutes(c.Routes, dict, auth),
	})
	return fsgen.Generate(filepath.Join(t.WebDir, "/lib/"+t.WebLib+"/controllers/"), underscore(c.Name)+".ex",
		render("controller", vars), "gen_phx_controller")
}

// GenJsonHandler ports gen_json_handler.ts.
func GenJsonHandler(g genfile.Generator, types genfile.Types) (string, error) {
	if g.Generate.HttpController == nil && g.Generate.Live == nil {
		return "", nil
	}
	n, t := g.Name, g.Target
	var src []genfile.Field
	if t := firstType(types, "ImmutableGlobal", "Schema"); t != nil {
		src = t.EX
	}
	idType := "id"
	if t.SchemaOptions.BinaryId {
		idType = "binary_id"
	}
	keys, payload := []string{}, []string{"id: " + specType(idType) + " | nil"}
	for _, f := range src {
		keys = append(keys, f.Key+": Map.get("+n.SingleSnake+", :"+f.Key+")")
		payload = append(payload, f.Key+": "+specType(f.Value)+" | nil")
	}
	schemaAlias, entityType := "", "map()"
	if schema := g.Generate.Schema; schema != "" {
		schemaAlias, entityType = "\n\n  alias "+g.App.AppNameCamel+"."+schema, schema+".t() | map()"
	}
	content := render("json_handler", tmpl.Merge(tmpl.FromNames(n), tmpl.Vars{
		"WebModule":    t.WebModule,
		"AppNameCamel": g.App.AppNameCamel,
		"payloadTypes": strings.Join(payload, ",\n          "),
		"renderKeys":   strings.Join(keys, ",\n      "),
		"schemaAlias":  schemaAlias,
		"entityType":   entityType,
	}))
	return fsgen.Generate(filepath.Join(t.WebDir, "lib/"+t.WebLib+"/controllers"), n.SingleSnake+"_json.ex",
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
	file := filepath.Join(g.Target.WebDir, "lib/"+g.Target.WebLib+"/router.ex")
	apiPipe := fsgen.MustRe(injshared.ApiScope, injshared.ApiScopeFlags)
	routed := fsgen.MustRe(`resources[\s(]+"/`+regexp.QuoteMeta(resource)+`",\s*`+regexp.QuoteMeta(controller)+`\b`, "")
	routes := "\nresources \"/" + resource + "\", " + controller + ", except: [:new, :edit]" +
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
		return mark.Mark(schemaDoc(s), "", "SCHEMA", "EX")
	}}}, fsgen.InjectOpts{Caller: "mark_schema"})
}

var schemaHead = regexp.MustCompile(`(?m)^(defmodule (\S+) do\n)`)

// schemaDoc: phx.gen.schema writes no @moduledoc; give the schema one with an ## Examples section.
func schemaDoc(s string) string {
	if strings.Contains(s, "@moduledoc") {
		return s
	}
	m := schemaHead.FindStringSubmatchIndex(s)
	if m == nil {
		return s
	}
	module := s[m[4]:m[5]]
	doc := "  @moduledoc \"\"\"\n  The " + module + " Ecto schema and its changeset.\n\n  ## Examples\n\n      " +
		module + ".changeset(%" + module + "{}, attrs)\n  \"\"\"\n"
	return s[:m[3]] + doc + s[m[3]:]
}

// authPlug ports auth_plug: RequireAccess for the genfile's auth_tags; __auth_tags__/0 lets
// mix swagger.update document them.
func authPlug(tags []string) string {
	if len(tags) == 0 {
		return ""
	}
	atoms := make([]string, len(tags))
	for i, t := range tags {
		atoms[i] = accessAtom(t)
	}
	quoted := jsonString(tags)
	return "plug AuthWeb.Plugs.RequireAccess, [" + strings.Join(atoms, ", ") + "]\n\n@doc false\ndef __auth_tags__, do: " + string(quoted) + "\n"
}

var plainAtom = regexp.MustCompile(`^[a-z_][a-zA-Z0-9_]*$`)

// accessAtom: atoms by convention, quoted when the name is not a plain identifier.
func accessAtom(tag string) string {
	if plainAtom.MatchString(tag) {
		return ":" + tag
	}
	return ":" + jsonString(tag)
}

func schemaFile(g genfile.Generator) string {
	return filepath.Join(g.App.LibDir, "lib/"+g.App.AppNameSnake+"/"+underscore(g.Generate.Schema)+".ex")
}

// SchemaExists ports schema_exists.
func SchemaExists(g genfile.Generator) bool { _, err := os.Stat(schemaFile(g)); return err == nil }

// jsonString is JSON.stringify: no HTML escaping.
func jsonString(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimSuffix(b.String(), "\n")
}
