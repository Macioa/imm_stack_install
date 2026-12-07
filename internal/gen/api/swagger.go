package api

// Ports the add_api parts of generators/init_phoenix/gen_swagger.ts (apiSwagger, gen_api_spec)
// and injectors/init_phoenix/inject_swagger_route.ts.

import (
	"path/filepath"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// SwaggerApp: a Phoenix app that serves Swagger: its OTP app, the lib dir its ApiSpec goes in,
// its router file and its ApiSpec module.
type SwaggerApp struct{ App, LibDir, Router, Spec string }

func ApiSwagger(a ApiAppData) SwaggerApp {
	app := a.Name()
	lib := filepath.Join(a.AppDir, app, "lib", app)
	return SwaggerApp{app, lib, filepath.Join(lib, "router.ex"), a.ApiNameCamel + ".ApiSpec"}
}

// GenApiSpec: an app's ApiSpec, next to its router.
func GenApiSpec(a ApiAppData, s SwaggerApp) (string, error) {
	return fsgen.Generate(s.LibDir, "api_spec.ex",
		render("api_spec", tmpl.Vars{"AppNameCamel": a.AppNameCamel, "spec": s.Spec}), "gen_api_spec")
}

func swaggerRoutes(a ApiAppData, s SwaggerApp) string {
	return "  # Swagger UI for this app's /api: the spec its release wrote, with runtime URLs merged in\n  if Application.compile_env(:" + a.AppNameSnake +
		", [:swagger, :serve_swagger], true) do\n    scope \"/\" do\n      get(\"/openapi.json\", " + a.AppNameCamel + ".Swagger.Spec, app: :" + s.App + ", spec: " + s.Spec +
		")\n\n      get(\"/swaggerui\", OpenApiSpex.Plug.SwaggerUI,\n        path: \"/openapi.json\",\n        persist_authorization: true,\n        oauth: [client_id: \"swagger\", use_pkce_with_authorization_code_grant: true]\n      )\n\n      get(\"/oauth2-redirect.html\", OpenApiSpex.Plug.SwaggerUIOAuth2Redirect, [])\n    end\n  end\n\n"
}

// InjectSwaggerRoute: Swagger's routes before the router's dev routes.
func InjectSwaggerRoute(a ApiAppData, s SwaggerApp) (string, error) {
	return fsgen.Inject(s.Router, []fsgen.Injection{
		{Kind: fsgen.Before, Pattern: `(  # Enable LiveDashboard in development\n)?  if Application\.compile_env\(:\w+, :dev_routes\) do`, Content: swaggerRoutes(a, s)},
	}, fsgen.InjectOpts{Caller: "inject_swagger_route"})
}
