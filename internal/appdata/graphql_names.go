package appdata

import "path/filepath"

// Ports utils/graphql_names.ts: names and files of the GraphQL server's app (<app>_graphql,
// GraphqlWeb), and whether a project has it.

// GraphqlApi ports GRAPHQL_API.
var GraphqlApi = struct{ ApiNameSnake, ApiNameCamel string }{"graphql", "GraphqlWeb"}

// GraphqlNameSet mirrors the TS GraphqlNames type.
type GraphqlNameSet struct {
	GraphqlApp string // my_app_graphql
	GraphqlDir string // <umbrella>/apps/my_app_graphql
	GraphqlLib string // <GraphqlDir>/lib/my_app_graphql
	// The ImmQL module, GraphqlWeb.GraphQL: the APIs, the repos and the whitelist and blacklist
	GraphqlFile string
	// GraphqlWeb.GraphQL.Auth: who may read each schema
	GraphqlAuthFile string
	GraphqlRouter   string
	GraphqlTestFile string
}

// GraphqlNames ports graphqlNames.
func GraphqlNames(a AppData) GraphqlNameSet {
	app := a.AppNameSnake + "_" + GraphqlApi.ApiNameSnake
	dir := filepath.Join(a.AppDir, app)
	lib := filepath.Join(dir, "lib", app)
	return GraphqlNameSet{
		GraphqlApp:      app,
		GraphqlDir:      dir,
		GraphqlLib:      lib,
		GraphqlFile:     filepath.Join(lib, "graphql.ex"),
		GraphqlAuthFile: filepath.Join(lib, "graphql/auth.ex"),
		GraphqlRouter:   filepath.Join(lib, "router.ex"),
		GraphqlTestFile: filepath.Join(dir, "test", app, "graphql_test.exs"),
	}
}

// HasGraphql ports has_graphql.
func HasGraphql(a AppData) bool { return exists(GraphqlNames(a).GraphqlFile) }
