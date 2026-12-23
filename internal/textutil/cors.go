package textutil

import "strconv"

// Ports utils/cors.ts: the CORS config of an endpoint app, per environment.

// ExpoPort ports EXPO_PORT.
const ExpoPort = 8081

// ProdOrigin ports PROD_ORIGIN.
const ProdOrigin = "https://app.example.com"

// DevCorsConfig ports devCorsConfig: credentialed browser requests require explicit origins, so dev
// allows local UI and node ports. RuntimeCorsConfig adds the web endpoint's PORT and any CORS_ORIGINS.
func DevCorsConfig(app string, mobile bool) string {
	expo := ""
	if mobile {
		expo = ", " + strconv.Itoa(ExpoPort)
	}
	return `config :` + app + `, CORSPlug,
  origin: for(host <- ["localhost", "127.0.0.1"], port <- [4000, 4100, 4200, 4300` + expo + ` | Enum.to_list(5173..5183)], do: "http://#{host}:#{port}"),
  credentials: true`
}

// RuntimeCorsConfig ports runtimeCorsConfig: every env (config/runtime.exs), once <App>.Settings is loaded.
func RuntimeCorsConfig(app, camel string) string {
	return `# Credentialed requests (the refresh cookie) need exact origins, never "*". A prod build allows only
# CORS_ORIGINS (comma-separated); others add them, and the web port, to config/<env>/config.exs's
cors_origins = "CORS_ORIGINS" |> ` + camel + `.Settings.get("") |> ` + camel + `.Utils.Env.list()
web_port = ` + camel + `.Settings.get("PORT", "4000")

config :` + app + `, CORSPlug,
  credentials: true,
  origin:
    if(config_env() == :prod,
      do: if(cors_origins == [], do: ["` + ProdOrigin + `"], else: cors_origins),
      else:
        Enum.uniq(
          List.wrap(Application.get_env(:` + app + `, CORSPlug)[:origin]) ++
            ["http://localhost:#{web_port}", "http://127.0.0.1:#{web_port}"] ++ cors_origins
        )
    )
`
}
