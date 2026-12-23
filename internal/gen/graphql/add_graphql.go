package graphql

// Ports composite/add_graphql/index.ts: adds a GraphQL server (imm_ql) over the schemas the given
// APIs use, as an app and release component of its own (<app>_graphql, graphql). A later run adds
// APIs to the same server.

import (
	"os"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/gen/api"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
)

// Opts mirrors AddGraphqlOptions; Port 0 is none.
type Opts struct{ Port int }

// addGraphqlApp: the app itself is an add_api app, so it runs, deploys and signs users in as every
// API does.
func addGraphqlApp(a appdata.AppData, o Opts) error {
	if _, err := os.Stat(appdata.GraphqlNames(a).GraphqlDir); err == nil {
		return nil
	}
	return api.AddApi(api.ResolvePort(api.ApiAppData{
		AppData:      a,
		ApiNameSnake: appdata.GraphqlApi.ApiNameSnake,
		ApiNameCamel: appdata.GraphqlApi.ApiNameCamel,
		ApiPort:      o.Port,
	}), api.Opts{KeepPackages: true})
}

func addGraphqlServer(a appdata.AppData, o Opts) error {
	if err := addGraphqlApp(a, o); err != nil {
		return err
	}
	if _, err := GenGraphqlModule(a); err != nil {
		return err
	}
	if _, err := GenGraphqlTest(a); err != nil {
		return err
	}
	if err := InjectGraphqlServer(a); err != nil {
		return err
	}
	if appdata.HasAuthApp(a) {
		return InjectGraphqlAuth(a)
	}
	return nil
}

// AddGraphql ports add_graphql.
func AddGraphql(a appdata.AppData, apis []string, o Opts) error {
	if !appdata.HasGraphql(a) {
		if err := addGraphqlServer(a, o); err != nil {
			return err
		}
	}
	if err := CoverApis(a, apis); err != nil {
		return err
	}
	_, err := components.InjectPackagesToDepManager(a)
	return err
}
