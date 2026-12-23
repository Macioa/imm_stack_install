package textutil

// Ports utils/security_headers.ts: security headers config per environment, read by the
// <App>.Plugs.SecurityHeaders plug on every endpoint. The base (config/config.exs) is strict, for
// test and prod. Dev and docker relax scripts and styles so LiveDashboard and Swagger UI render.
// Prod adds the UI's API origins from CSP_CONNECT_SRC (config/runtime.exs).

// SecurityHeadersConfig ports securityHeadersConfig: the base (config/config.exs), strict headers
// and CSP, which each env's config overrides entry by entry.
func SecurityHeadersConfig(app string) string {
	return `# Security headers on every response of every endpoint (Plugs.SecurityHeaders): strict
# here, for test and prod. Each env's config overrides single entries, and nil drops one.
# connect-src also gets the origin of every *_URL in config :` + app + `, :ui, and CSP_CONNECT_SRC
# (config/runtime.exs) adds more. 'wasm-unsafe-eval' lets the UI run its WebAssembly (Rive), and
# 'unsafe-inline' styles let its CSS-in-JS inject <style> tags (scripts stay strict).
config :` + app + `, :security_headers,
  headers: [
    "x-frame-options": "DENY",
    "x-content-type-options": "nosniff",
    "referrer-policy": "strict-origin-when-cross-origin",
    "permissions-policy": "geolocation=(), microphone=(), camera=()",
    "x-permitted-cross-domain-policies": "none"
  ],
  csp: [
    default_src: "'self'",
    script_src: "'self' 'wasm-unsafe-eval'",
    style_src: "'self' 'unsafe-inline'",
    img_src: "'self' data: blob:",
    font_src: "'self' data:",
    connect_src: "'self'",
    frame_ancestors: "'none'",
    base_uri: "'self'",
    form_action: "'self'"
  ]
`
}

// RelaxedSecurityHeadersConfig ports relaxedSecurityHeadersConfig: dev and docker, where
// LiveDashboard and Swagger UI need inline scripts and styles, and Swagger UI loads from cdnjs.
func RelaxedSecurityHeadersConfig(app string) string {
	return `# LiveDashboard and Swagger UI run inline scripts and styles, and Swagger UI loads from cdnjs
config :` + app + `, :security_headers,
  csp: [
    script_src: "'self' 'unsafe-inline' 'wasm-unsafe-eval' https://cdnjs.cloudflare.com",
    style_src: "'self' 'unsafe-inline' https://cdnjs.cloudflare.com"
  ]`
}

// RuntimeSecurityHeadersConfig ports runtimeSecurityHeadersConfig: runtime (config/runtime.exs,
// every env), more connect-src origins from CSP_CONNECT_SRC.
func RuntimeSecurityHeadersConfig(app, camel string) string {
	return `# More connect-src origins for the security headers' CSP, comma-separated: the API and socket
# origins the UI calls in prod (other envs take them from config :` + app + `, :ui)
config :` + app + `, :security_headers,
  extra_connect_src: "CSP_CONNECT_SRC" |> ` + camel + `.Settings.get() |> ` + camel + `.Utils.Env.list()
`
}
