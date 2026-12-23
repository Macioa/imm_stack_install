package graphql

// Ports readers/get_graphql_sources.ts: what the GraphQL server needs to know of an API: the repo of
// schemas kept in the API's own app, and for each generated entity its schema, access rule and
// database.
//
// ImmQL finds the schemas itself when it compiles. A schema no generated controller serves gets no
// rule here, so it answers "Forbidden" until someone writes one.

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/db"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/names"
)

// GraphqlEntity mirrors the TS GraphqlEntity type.
type GraphqlEntity struct {
	Schema   string // MyApp.Report
	Rule     string // Its entry in the access rules, empty when its controller declares none GraphQL can check
	Repo     string // Its repo, empty for the main one
	Embedded bool   // Whether it has an embedded (imm_embed) field
}

const tag = `:(?:\w+|"[^"]+")`

var (
	entityRe      = regexp.MustCompile(`alias ([\w.]+)Context\b`)
	contextRepoRe = regexp.MustCompile(`alias ([\w.]+), as: Repo\b`)
	checkableRule = regexp.MustCompile(`^(?:access: \[` + tag + `(?:, ` + tag + `)*\]|owner: \[account: :current\]|, )+$`)
	ownSchemaRe   = regexp.MustCompile(`(?m)^\s*schema\(?\s*"`)
	signedIn      = []string{":user", ":public"}
)

// elixirFiles: the .ex files under dir, a folder's files before its subfolders' (readdirSync recursive).
func elixirFiles(dir string) []string {
	out := []string{}
	for queue := []string{dir}; len(queue) > 0; queue = queue[1:] {
		entries, _ := os.ReadDir(queue[0])
		for _, e := range entries {
			path := filepath.Join(queue[0], e.Name())
			switch {
			case e.IsDir():
				queue = append(queue, path)
			case strings.HasSuffix(e.Name(), ".ex"):
				out = append(out, path)
			}
		}
	}
	return out
}

// GetApiNames ports get_api_names: the project's APIs by their add_api name (web, billing), without
// the GraphQL server.
func GetApiNames(a appdata.AppData) []string {
	out := []string{}
	for _, dir := range a.WebApiDirs {
		name := strings.Replace(filepath.Base(dir), a.AppNameSnake+"_", "", 1)
		if name != appdata.GraphqlApi.ApiNameSnake {
			out = append(out, name)
		}
	}
	return out
}

// apiAppName is api_paths(...).apiAppName.
func apiAppName(a appdata.AppData, api string) string { return a.AppNameSnake + "_" + api }

func apiLib(a appdata.AppData, api string) string {
	return filepath.Join(a.AppDir, apiAppName(a, api), "lib")
}

// declaredAuth: the @auth a controller declares right above an action.
func declaredAuth(controller, action string) string {
	m := regexp.MustCompile(`@auth ([^\n]+)\n\s*def ` + action + `\(`).FindStringSubmatch(controller)
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[1])
}

// ruleOf: GraphQL reads with one rule per schema, so list and get have to agree on it.
func ruleOf(controller string) string {
	agreed := declaredAuth(controller, "index")
	if agreed != declaredAuth(controller, "show") {
		agreed = ""
	}
	switch {
	case slices.Contains(signedIn, agreed):
		return ":user"
	case checkableRule.MatchString(agreed):
		return "[" + agreed + "]"
	}
	return ""
}

func toEntity(a appdata.AppData, controller, schema string) GraphqlEntity {
	parts := strings.Split(schema, ".")
	file := names.CamelToSnake(parts[len(parts)-1])
	context := fsgen.ReadIfExists(filepath.Join(a.LibDir, "lib/"+file+"_context.ex"))
	module := fsgen.ReadIfExists(filepath.Join(a.LibDir, "lib/"+a.AppNameSnake+"/"+file+".ex"))
	repo := ""
	if m := contextRepoRe.FindStringSubmatch(context); m != nil {
		repo = m[1]
	}
	if repo == db.DbNames(a, a.AppNameSnake, nil).Repo {
		repo = ""
	}
	return GraphqlEntity{Schema: schema, Rule: ruleOf(controller), Repo: repo, Embedded: strings.Contains(module, "ImmEmbed.Schema")}
}

func controllerEntities(a appdata.AppData, file string) []GraphqlEntity {
	controller, out := fsgen.ReadIfExists(file), []GraphqlEntity{}
	for _, m := range entityRe.FindAllStringSubmatch(controller, -1) {
		if regexp.MustCompile(`alias ` + m[1] + `\r?\n`).MatchString(controller) {
			out = append(out, toEntity(a, controller, m[1]))
		}
	}
	return out
}

// GetGraphqlEntities ports get_graphql_entities: the generated entities an API serves.
func GetGraphqlEntities(a appdata.AppData, api string) []GraphqlEntity {
	out := []GraphqlEntity{}
	for _, file := range elixirFiles(apiLib(a, api)) {
		if strings.HasSuffix(file, "_controller.ex") {
			out = append(out, controllerEntities(a, file)...)
		}
	}
	return out
}

// HasOwnSchemas ports has_own_schemas: whether the API's own app defines schemas, as billing does.
func HasOwnSchemas(a appdata.AppData, api string) bool {
	return slices.ContainsFunc(elixirFiles(apiLib(a, api)), func(file string) bool {
		return ownSchemaRe.MatchString(fsgen.ReadIfExists(file))
	})
}

// GetOwnRepo ports get_own_repo: the repo of an API's own schemas: its database's when it has one
// (add_db), else empty for the main one.
func GetOwnRepo(a appdata.AppData, api string) string {
	n := db.DbNames(a, api, nil)
	if _, err := os.Stat(n.DbDir); err != nil {
		return ""
	}
	return n.Repo
}
