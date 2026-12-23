package auth

// Ports injectors/add_auth/inject_swagger_auth.ts (and the SwaggerApp paths and route injection
// it uses from generators/init_phoenix/gen_swagger.ts and injectors/init_phoenix/inject_swagger_route.ts).

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/gen/api"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/run"
)

type swaggerApp struct{ app, libDir, router, spec string }

func webSwagger(a api.ApiAppData) swaggerApp {
	app := a.AppNameSnake + "_web"
	lib := filepath.Join(a.AppDir, app, "lib", a.AppNameSnake+"_web")
	return swaggerApp{app, lib, filepath.Join(lib, "router.ex"), a.AppNameCamel + "Web.ApiSpec"}
}

func apiSwagger(a api.ApiAppData) swaggerApp {
	app := a.AppNameSnake + "_" + a.ApiNameSnake
	lib := filepath.Join(a.AppDir, app, "lib", app)
	return swaggerApp{app, lib, filepath.Join(lib, "router.ex"), a.ApiNameCamel + ".ApiSpec"}
}

const swaggerSecurity = ",\n      components: %{securitySchemes: %{\"auth\" => auth_scheme()}},\n      security: [%{\"auth\" => []}]"

// authScheme: base is an Elixir expression for where the browser reaches the auth app ("" on the auth app itself).
func authScheme(base, description string) string {
	return "\n  defp auth_scheme do\n    auth_url = " + base +
		"\n    token_url = auth_url <> \"/api/oauth/token\"\n\n    %{\n      type: \"oauth2\",\n      description: \"" + description +
		"\",\n      flows: %{\n        password: %{tokenUrl: token_url, scopes: %{}},\n        authorizationCode: %{authorizationUrl: auth_url <> \"/oauth/authorize\", tokenUrl: token_url, scopes: %{}}\n      }\n    }\n  end\n"
}

// webAuthUrl: the web and API apps reach auth on its own server: at AUTH_URL when auth runs on its
// own (compose isolated), at the UI's AUTH_URL in development, else at AUTH_PORT on this host.
func webAuthUrl(snake, camel string) string {
	return "\n  defp auth_url do\n    " + camel + ".Settings.get(\"AUTH_URL\") || Application.get_env(:" +
		snake + ", :ui, [])[:AUTH_URL] ||\n      \"http://localhost:#{" + camel + ".Settings.get(\"AUTH_PORT\", \"4001\")}\"\n  end\n"
}

func injectAuthScheme(s swaggerApp, functions string) error {
	file := s.libDir + "/api_spec.ex"
	if _, err := os.Stat(file); err != nil {
		return nil
	}
	_, err := whole(file, "inject_swagger_auth", func(c string) string {
		if strings.Contains(c, "auth_scheme()") {
			return c
		}
		c = rep(c, `servers: \[%\{url: "\/"\}\]`, "", "$&"+escapeRepl(swaggerSecurity))
		return rep(c, `\n  end\nend\s*$`, "", "\n  end\n"+escapeRepl(functions)+"end\n")
	})
	return err
}

// InjectApiAuthScheme ports inject_api_auth_scheme: an app on its own server (its ApiSpec in libDir)
// signs in through the auth app's.
func InjectApiAuthScheme(a appdata.AppData, libDir string) error {
	return injectAuthScheme(swaggerApp{libDir: libDir},
		authScheme("auth_url()", "Signs in through the auth app and sends its access token as a Bearer header.")+webAuthUrl(a.AppNameSnake, a.AppNameCamel))
}

// otherApiApps ports other_api_apps: the add_api apps (each <app>_<api> with an ApiSpec), but for the auth app.
func otherApiApps(appDir string, auth, web swaggerApp) []swaggerApp {
	entries, _ := os.ReadDir(appDir)
	out := []swaggerApp{}
	for _, e := range entries {
		dir := e.Name()
		lib := filepath.Join(appDir, dir, "lib", dir)
		if dir == auth.app || dir == web.app || !exists(filepath.Join(lib, "api_spec.ex")) {
			continue
		}
		out = append(out, swaggerApp{app: dir, libDir: lib})
	}
	return out
}

func swaggerRoutes(s swaggerApp) string {
	return "  if Application.compile_env(:imm_spec_n_swag, :serve_swagger, true) do\n    scope \"/\" do\n      get(\"/openapi.json\", ImmSpecNSwag.Spec, app: :" + s.app + ", spec: " + s.spec +
		")\n\n      get(\"/swaggerui\", OpenApiSpex.Plug.SwaggerUI,\n        path: \"/openapi.json\",\n        persist_authorization: true,\n        oauth: [client_id: \"swagger\", use_pkce_with_authorization_code_grant: true]\n      )\n\n      get(\"/oauth2-redirect.html\", OpenApiSpex.Plug.SwaggerUIOAuth2Redirect, [])\n    end\n  end\n\n"
}

func injectSwaggerRoute(s swaggerApp) error {
	// The cached auth router already holds the routes when it was copied from the bundler's output
	if raw, err := os.ReadFile(s.router); err != nil || strings.Contains(string(raw), "OpenApiSpex.Plug.SwaggerUI") {
		return err
	}
	_, err := fsgen.Inject(s.router, []fsgen.Injection{
		{Kind: fsgen.Before, Pattern: `(  # Enable LiveDashboard in development\n)?  if Application\.compile_env\(:\w+, :dev_routes\) do`, Content: swaggerRoutes(s)},
	}, fsgen.InjectOpts{Caller: "inject_swagger_route"})
	return err
}

// swaggerAuth: sign in for Swagger UI in the specs of the web app, every add_api app and the auth
// app, and Swagger's routes in the auth router.
func swaggerAuth(a api.ApiAppData) error {
	auth, web := apiSwagger(a), webSwagger(a)
	for _, app := range append([]swaggerApp{web}, otherApiApps(a.AppDir, auth, web)...) {
		if err := InjectApiAuthScheme(a.AppData, app.libDir); err != nil {
			return err
		}
	}
	if err := injectAuthScheme(auth, authScheme(`""`, "Signs in on this app and sends its access token as a Bearer header.")); err != nil {
		return err
	}
	// add_auth wrote the auth app's router over the one add_api gave Swagger's routes to
	return injectSwaggerRoute(auth)
}

// swaggerUpdate writes every app's spec; a failure only warns. IMM_RELEASE_SHAKE skips the custom
// compiler's UI build (pnpm install + vite, ~4s) inside that compile; the next mix compile builds the UIs.
func swaggerUpdate(a api.ApiAppData) {
	if _, err := run.Shell(a.UmbrellaDir, "mix swagger.update", run.Opts{Caller: "swagger_update", Env: []string{"IMM_RELEASE_SHAKE=true"}}); err != nil {
		logx.Log(1, "YELLOW", "\nWarning: mix swagger.update failed: "+err.Error())
	}
}
