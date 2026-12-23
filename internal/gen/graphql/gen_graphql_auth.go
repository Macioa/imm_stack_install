package graphql

import (
	"path/filepath"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// authWeb is AUTH_API.ApiNameCamel (generators/add_payments/payments_app_data.ts).
const authWeb = "AuthWeb"

func authContent(a appdata.AppData) string {
	return render("graphql_auth", tmpl.Vars{"AppNameCamel": a.AppNameCamel, "AUTH_API.ApiNameCamel": authWeb})
}

// GenGraphqlAuth ports gen_graphql_auth: the server's access rules module, for a project with the
// auth app. It is written once.
func GenGraphqlAuth(a appdata.AppData) (string, error) {
	return fsgen.GenerateOnce(filepath.Join(appdata.GraphqlNames(a).GraphqlLib, "graphql"), "auth.ex", authContent(a), "gen_graphql_auth")
}
