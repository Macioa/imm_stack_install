package api

// Ports inject_api_auth_scheme of injectors/add_auth/inject_swagger_auth.ts, the part add_api
// calls: an API app added after auth signs in to Swagger UI through the auth app. The rest of that
// file (add_auth's own run) is in internal/gen/auth, which imports this package.

import (
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/injshared"
)

const swaggerSecurity = ",\n      components: %{securitySchemes: %{\"auth\" => auth_scheme()}},\n      security: [%{\"auth\" => []}]"

func authScheme(base, description string) string {
	return "\n  defp auth_scheme do\n    auth_url = " + base +
		"\n    token_url = auth_url <> \"/api/oauth/token\"\n\n    %{\n      type: \"oauth2\",\n      description: \"" + description +
		"\",\n      flows: %{\n        password: %{tokenUrl: token_url, scopes: %{}},\n        authorizationCode: %{authorizationUrl: auth_url <> \"/oauth/authorize\", tokenUrl: token_url, scopes: %{}}\n      }\n    }\n  end\n"
}

func webAuthUrl(a appdata.AppData) string {
	return "\n  defp auth_url do\n    " + a.AppNameCamel + ".Settings.get(\"AUTH_URL\") || Application.get_env(:" + a.AppNameSnake +
		", :ui, [])[:AUTH_URL] ||\n      \"http://localhost:#{" + a.AppNameCamel + ".Settings.get(\"AUTH_PORT\", \"4001\")}\"\n  end\n"
}

var (
	specServers = fsgen.MustRe(`servers: \[%\{url: "\/"\}\]`, "")
	specEnd     = fsgen.MustRe(`\n  end\nend\s*$`, "")
)

// withAuth: only once, the scheme's name marks a spec that already has it.
func withAuth(functions string) func(string) string {
	return func(content string) string {
		if strings.Contains(content, "auth_scheme()") {
			return content
		}
		content = fsgen.JSReplaceFunc(specServers, "", content, func(match string) string { return match + swaggerSecurity })
		return fsgen.JSReplaceFunc(specEnd, "", content, func(string) string { return "\n  end\n" + functions + "end\n" })
	}
}

func injectAuthScheme(s SwaggerApp, functions string) (string, error) {
	return injshared.RewriteIfExists(s.LibDir+"/api_spec.ex", withAuth(functions), "inject_swagger_auth")
}

// InjectApiAuthScheme: an app on its own server signs in through the auth app's.
func InjectApiAuthScheme(a appdata.AppData, s SwaggerApp) (string, error) {
	return injectAuthScheme(s,
		authScheme("auth_url()", "Signs in through the auth app and sends its access token as a Bearer header.")+webAuthUrl(a))
}
