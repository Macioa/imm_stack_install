// Package api ports generators/add_api, injectors/add_api and composite/add_api.
package api

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/db"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/gen/initdocker"
	"github.com/Macioa/imm_stack_install/internal/injshared"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/mark"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

//go:embed templates/*.tmpl
var templates embed.FS

// ApiAppData mirrors the TS ApiAppData.
type ApiAppData struct {
	appdata.AppData
	ApiNameSnake string
	ApiNameCamel string
	ApiPort      int
	ApiPortEnv   string
}

func (a ApiAppData) Name() string { return a.AppNameSnake + "_" + a.ApiNameSnake }

func render(name string, vars tmpl.Vars) string {
	raw, err := templates.ReadFile("templates/" + name + ".tmpl")
	if err != nil {
		panic(err)
	}
	return tmpl.Must(string(raw), vars)
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func vars(a ApiAppData) tmpl.Vars {
	return tmpl.Merge(tmpl.FromApp(a.AppData), tmpl.Vars{
		"ApiNameSnake":  a.ApiNameSnake,
		"ApiNameCamel":  a.ApiNameCamel,
		"apiAppName":    a.Name(),
		"port":          strconv.Itoa(a.ApiPort),
		"portEnv":       a.ApiPortEnv,
		"signingKey":    randHex(8),
		"encryptionKey": randHex(8),
		// fallback_controller_content(ApiNameCamel, { html: false })
		"WebModule": a.ApiNameCamel,
		"views":     "json: " + a.ApiNameCamel + ".ErrorJSON",
		"mainDbRepoForTestAliasSinceOnlyDbAppListsIt": db.DbNames(a.AppData, a.AppNameSnake, nil).Repo,
	})
}

type file struct{ tmpl, dir, name, caller string }

// files lists every generator in composite/add_api order, dirs relative to AppDir unless absolute-marked.
func files(a ApiAppData) []file {
	app, lib := a.Name(), a.Name()+"/lib/"+a.AppNameSnake+"_"+a.ApiNameSnake
	return []file{
		{"mix_exs", app, "mix.exs", "add_api_mix_exs"},
		{"web_module", app + "/lib", app + ".ex", "add_api_web_module"},
		{"endpoint", lib, "endpoint.ex", "add_api_endpoint"},
		{"router", lib, "router.ex", "add_api_router"},
		{"application", lib, "application.ex", "add_api_application"},
		{"telemetry", lib, "telemetry.ex", "add_api_telemetry"},
		{"gettext", lib, "gettext.ex", "add_api_gettext"},
		{"user_socket", app + "/lib/channels", "user_socket.ex", "add_api_user_socket"},
		{"error_json", lib + "/controllers", "error_json.ex", "add_api_error_json"},
		{"fallback_controller", lib + "/controllers", "fallback_controller.ex", "add_api_fallback_controller"},
		{"page_controller", lib + "/controllers", "page_controller.ex", "add_api_page_controller"},
		{"status_controller", lib + "/controllers", "status_controller.ex", "add_api_status_controller"},
		{"conn_case", app + "/test/support", "conn_case.ex", "add_api_conn_case"},
		{"", app + "/test", "test_helper.exs", "add_api_test_helper"},
		{"error_json_test", app + "/test/" + a.AppNameSnake + "_" + a.ApiNameSnake + "/controllers", "error_json_test.exs", "add_api_error_json_test"},
		{"readme", app, "README.md", "add_api_readme"},
	}
}

func generate(a ApiAppData, f file) (string, error) {
	content := "ExUnit.start(exclude: [:db])"
	if f.tmpl != "" {
		content = render(f.tmpl, vars(a))
	}
	if f.tmpl == "router" {
		content = mark.Mark(content, "", "ROUTER", "EX")
	}
	return fsgen.Generate(filepath.Join(a.AppDir, f.dir), f.name, content, f.caller)
}

func gitignore(a ApiAppData) (string, error) {
	mix := render("mix_ignore", nil)
	return fsgen.Generate(filepath.Join(a.AppDir, a.Name()), ".gitignore",
		render("endpoint_ignore", tmpl.Vars{"mixIgnore": mix, "appName": a.Name()}), "gen_gitignore_api")
}

// AddApi ports composite/add_api: generators in parallel, then injectors in parallel.
func AddApi(a ApiAppData, opts ...Opts) error {
	logx.Log(2, "BLUE", "\nGenerating Web API: "+a.Name()+"...")
	steps := []cmdutil.Step{}
	for _, f := range files(a) {
		steps = append(steps, func() (string, error) { return generate(a, f) })
	}
	steps = append(steps, func() (string, error) { return gitignore(a) })
	if err := cmdutil.Parallel(steps...); err != nil {
		return err
	}
	if err := Inject(a); err != nil {
		return err
	}
	// Its ApiSpec, and Swagger's routes in its router (add_auth adds them again to its own router)
	sw := ApiSwagger(a)
	if _, err := GenApiSpec(a, sw); err != nil {
		return err
	}
	if signsIn(a) {
		if _, err := InjectApiAuthScheme(a.AppData, sw); err != nil {
			return err
		}
	}
	if _, err := InjectSwaggerRoute(a, sw); err != nil {
		return err
	}
	if JoinExistingAuthApp != nil && exists(a.AuthAppDir) {
		if err := JoinExistingAuthApp(a.AppData, a.ApiNameSnake); err != nil {
			return err
		}
	}
	// The release config, after the API config writes config.exs
	if _, err := components.InjectComponentToConfig(a.AppData, a.ApiNameSnake, a.Name(), ""); err != nil {
		return err
	}
	if len(opts) == 0 || !opts[0].KeepPackages {
		if _, err := components.InjectPackagesToDepManager(a.AppData); err != nil {
			return err
		}
	}
	if err := initdocker.SyncDocker(a.AppData); err != nil {
		return err
	}
	logx.Log(2, "GREEN", "\nWeb API "+a.Name()+" generated successfully!")
	return nil
}

// authApiNameSnake is AUTH_API.ApiNameSnake (generators/add_payments/payments_app_data.ts).
const authApiNameSnake = "auth"

// signsIn: signing in through auth, once there is an auth app; the auth app gets its own from add_auth.
func signsIn(a ApiAppData) bool {
	return appdata.HasAuthApp(a.AppData) && a.ApiNameSnake != authApiNameSnake
}

// JoinExistingAuthApp ports add_auth_app_auth(apiAppData, ApiNameSnake): an API added after
// add_auth goes behind the auth app. internal/gen/auth sets it in init() (it imports this package).
var JoinExistingAuthApp func(a appdata.AppData, name string) error

func exists(path string) bool {
	_, err := os.Stat(path)
	return path != "" && err == nil
}

// Opts ports add_api's options: KeepPackages is movePackages: false, for a caller that adds
// packages to the new app itself and moves them after (add_auth).
type Opts struct{ KeepPackages bool }

// Inject runs the add_api injectors on the live umbrella config (also used by -add_auth).
func Inject(a ApiAppData) error {
	logx.Log(2, "BLUE", "\nInjecting API into umbrella configuration...")
	if err := cmdutil.Parallel(
		func() (string, error) { return injectUmbrellaMix(a) },
		func() (string, error) { return injectConfig(a) },
		func() (string, error) { return injectDevConfig(a) },
		func() (string, error) { return injectRuntimeConfig(a) },
		func() (string, error) { return injectProdConfig(a) },
	); err != nil {
		return err
	}
	return nil
}

// --- injectors ---

var appsRe = regexp.MustCompile(`apps:\s*\[([^\]]*)\]`)
var applicationsRe = regexp.MustCompile(`applications:\s*\[([^\]]*)\]`)

func appendList(content string, re *regexp.Regexp, has, item, label string) string {
	m := re.FindStringSubmatchIndex(content)
	if m == nil {
		return content
	}
	list := content[m[2]:m[3]]
	if strings.Contains(list, has) {
		return content
	}
	parts := []string{}
	for _, s := range strings.Split(list, ",") {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	parts = append(parts, item)
	return content[:m[0]] + label + ": [" + strings.Join(parts, ", ") + "]" + content[m[1]:]
}

func injectUmbrellaMix(a ApiAppData) (string, error) {
	n := a.Name()
	return fsgen.Inject(filepath.Join(a.UmbrellaDir, "mix.exs"), []fsgen.Injection{
		{Kind: fsgen.Replace, Fn: func(c string) string { return appendList(c, appsRe, ":"+n, ":"+n, "apps") }},
		{Kind: fsgen.Replace, Fn: func(c string) string { return appendList(c, applicationsRe, n+":", n+": :permanent", "applications") }},
	}, fsgen.InjectOpts{Caller: "inject_api_to_umbrella_mix"})
}

func injectConfig(a ApiAppData) (string, error) {
	n, camel := a.Name(), a.AppNameCamel
	content := "\nconfig :" + n + ",\n  generators: [context_app: :" + a.AppNameSnake + ", binary_id: true]\n\n" +
		"config :" + n + ", " + a.ApiNameCamel + ".Endpoint,\n  url: [host: \"localhost\"],\n  adapter: Bandit.PhoenixAdapter,\n  render_errors: [\n    formats: [json: " +
		a.ApiNameCamel + ".ErrorJSON],\n    layout: false\n  ],\n  pubsub_server: " + camel + ".PubSub,\n  live_view: [signing_salt: \"" + randHex(8) + "\"]\n\n"
	return fsgen.Inject(filepath.Join(a.UmbrellaDir, "config/config.exs"), []fsgen.Injection{
		{Kind: fsgen.Before, Pattern: `config\s+:logger`, Content: content},
	}, fsgen.InjectOpts{Caller: "inject_api_to_config"})
}

func devConfigFile(umbrella string) string {
	return filepath.Join(umbrella, "config", "dev", "config.exs")
}

var devPortRe = regexp.MustCompile(`get_env\("\w*PORT\w*",\s*"(\d+)"\)`)
var trailingNum = regexp.MustCompile(`\d+$`)

func usedPorts(content string) []int {
	out := []int{}
	for _, m := range devPortRe.FindAllStringSubmatch(content, -1) {
		p, _ := strconv.Atoi(m[1])
		out = append(out, p)
	}
	return out
}

func nextPort(content string) int {
	best := 4000
	for _, p := range usedPorts(content) {
		best = max(best, p)
	}
	return best + 1
}

func devPort(content, apiSnake string, port int, portEnv string) (int, string) {
	named := strings.ToUpper(apiSnake) + "_PORT"
	if port != 0 {
		if portEnv == "" {
			portEnv = named
		}
		return port, portEnv
	}
	num := trailingNum.FindString(apiSnake)
	if num == "" {
		return nextPort(content), named
	}
	n, _ := strconv.Atoi(num)
	preferred := 4000 + n - 1
	for _, p := range usedPorts(content) {
		if p == preferred {
			return nextPort(content), "PORT" + num
		}
	}
	return preferred, "PORT" + num
}

// ResolvePort ports resolve_api_port: picks the dev port once before generation.
func ResolvePort(a ApiAppData) ApiAppData {
	raw, _ := os.ReadFile(devConfigFile(a.UmbrellaDir))
	a.ApiPort, a.ApiPortEnv = devPort(string(raw), a.ApiNameSnake, a.ApiPort, "")
	return a
}

var devRoutesRe = regexp.MustCompile(`# Enable dev routes`)

func injectDevConfig(a ApiAppData) (string, error) {
	n := a.Name()
	upper := strings.ToUpper(a.ApiNameSnake)
	secret := randHex(32)
	endpoint := func(content string) string {
		port, env := devPort(content, a.ApiNameSnake, a.ApiPort, a.ApiPortEnv)
		p := strconv.Itoa(port)
		return "\nconfig :" + n + ", " + a.ApiNameCamel + ".Endpoint,\n  http: [ip: {0, 0, 0, 0}, port: System.get_env(\"" + env + "\", \"" + p +
			"\") |> String.to_integer()],\n  check_origin: false,\n  code_reloader: true,\n  debug_errors: true,\n  secret_key_base: \"" + secret +
			"\",\n  watchers: []\n\n# The UI reaches this API as VITE_UI_" + upper + "_URL, following its port\nconfig :" + a.AppNameSnake + ", :ui, " +
			upper + "_URL: \"http://localhost:#{System.get_env(\"" + env + "\", \"" + p + "\")}\"\n\n"
	}
	return fsgen.Inject(devConfigFile(a.UmbrellaDir), []fsgen.Injection{
		{Kind: fsgen.Replace, Fn: func(c string) string {
			loc := devRoutesRe.FindStringIndex(c)
			if loc == nil {
				return c
			}
			return c[:loc[0]] + endpoint(c) + c[loc[0]:]
		}},
		{Kind: fsgen.Before, Pattern: `config\s+:logger`, Content: "config :" + n + ", dev_routes: true\n"},
	}, fsgen.InjectOpts{Caller: "inject_api_to_dev_config"})
}

// The web endpoint's server switch; each API's runtime config follows it
var webServerSwitch = regexp.MustCompile(`(\nif [^\n]*"PHX_SERVER"[^\n]* do\n  config :\w+_web, \w+Web\.Endpoint, server: true\nend\n)`)

// servesWhen ports injectors/release/inject_release_runtime_config.ts servesWhen.
func servesWhen(camel string) string {
	return camel + `.Settings.get("PHX_SERVER") || ` + camel + `.Settings.prod?()`
}

// apiRuntimeConfig: outside the web endpoint's prod block, so a release of the API alone configures
// itself: its port from the same setting and default as dev, served as web is, its own secret in prod,
// which a release without the API (a worker, a queue) does not have.
// In prod it binds IPv6 on every interface, as the web endpoint does; dev keeps its own IPv4 bind.
func apiRuntimeConfig(a ApiAppData) string {
	app, endpoint := a.Name(), a.ApiNameCamel+".Endpoint"
	return "\n# " + a.ApiNameSnake + " endpoint (immutable -add_api): its own port, whether it runs alone or with web\nconfig :" + app + ", " + endpoint +
		",\n  http: [port: String.to_integer(" + a.AppNameCamel + ".Settings.get(\"" + a.ApiPortEnv + "\", \"" + strconv.Itoa(a.ApiPort) + "\"))]\n\n" +
		"if config_env() == :prod, do: config(:" + app + ", " + endpoint + ", http: [ip: {0, 0, 0, 0, 0, 0, 0, 0}])\n\n" +
		"if " + servesWhen(a.AppNameCamel) + ", do: config(:" + app + ", " + endpoint + ", server: true)\n" +
		"if config_env() == :prod and " + injshared.ReleaseHolds(endpoint) + ", do: config(:" + app + ", " + endpoint + ", " + injshared.SecretKeyBase(a.AppNameCamel) + ")\n"
}

func injectRuntimeConfig(a ApiAppData) (string, error) {
	block := apiRuntimeConfig(a)
	return fsgen.Inject(filepath.Join(a.UmbrellaDir, "config/runtime.exs"), []fsgen.Injection{
		{Kind: fsgen.Replace, Fn: func(c string) string {
			if strings.Contains(c, a.ApiNameCamel+".Endpoint,") {
				return c
			}
			loc := webServerSwitch.FindStringIndex(c)
			if loc == nil {
				return c
			}
			return c[:loc[1]] + block + c[loc[1]:]
		}},
	}, fsgen.InjectOpts{Caller: "inject_api_to_runtime_config"})
}

// injectProdConfig ports inject_api_to_prod_config: the API app is HTTPS-only in prod, force_ssl
// on its endpoint and Secure session cookies (the endpoint reads :secure_cookies at compile time).
func injectProdConfig(a ApiAppData) (string, error) {
	n := a.Name()
	marker := "config :" + n + ", " + a.ApiNameCamel + ".Endpoint,\n  force_ssl:"
	block := "\n" + marker + " [\n    rewrite_on: [:x_forwarded_proto],\n    exclude: [hosts: [\"localhost\", \"127.0.0.1\"]]\n  ]\n\nconfig :" + n + ", :secure_cookies, true\n"
	return fsgen.InjectOnce(filepath.Join(a.UmbrellaDir, "config", "prod", "config.exs"), marker, []fsgen.Injection{
		{Kind: fsgen.Replace, Fn: func(c string) string { return strings.TrimRight(c, " \t\r\n") + "\n" + block }},
	}, fsgen.InjectOpts{Caller: "inject_api_to_prod_config"})
}

var depLineRe = regexp.MustCompile(`(?m)^\s*(\{:[a-z0-9_]+,[^\n]*\}),?\s*$`)

// BasePackages lists the package deps add_api's mix.exs template declares (no umbrella or
// dep-manager entries): the deps a cached app whose packages were already moved lacks.
func BasePackages(a ApiAppData) []string {
	out := []string{}
	for _, m := range depLineRe.FindAllStringSubmatch(render("mix_exs", vars(a)), -1) {
		if !strings.Contains(m[1], "in_umbrella") && !strings.HasPrefix(m[1], "{:imm_dep_manager") {
			out = append(out, m[1])
		}
	}
	return out
}
