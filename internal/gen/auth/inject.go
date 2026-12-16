// Package auth ports composite/add_auth and injectors/add_auth. New files come from the cached
// add_auth output (renamed, fresh secrets, new migration timestamps); every edit to an existing
// file is a Go port of its TS injector so it works on in-progress projects.
package auth

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/gen/api"
	"github.com/Macioa/imm_stack_install/internal/ojson"
)

const mailpitUIPort = "8025"

var configEnvs = []string{"dev", "test", "prod", "docker"}

func envConfig(umbrella, env string) string {
	return filepath.Join(umbrella, "config", env, "config.exs")
}

// rep is String.prototype.replace with a JS pattern and replacement string.
func rep(content, pattern, flags, repl string) string {
	return fsgen.JSReplace(fsgen.MustRe(pattern, flags), flags, content, repl)
}

func q(s string) string { return regexp.QuoteMeta(s) }

func randomHex(n int) string { b := make([]byte, n); _, _ = rand.Read(b); return hex.EncodeToString(b) }

func randomB64(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.StdEncoding.EncodeToString(b)
}

func whole(file, caller string, fn func(string) string) (string, error) {
	return fsgen.Inject(file, []fsgen.Injection{{Kind: fsgen.Replace, Fn: fn}}, fsgen.InjectOpts{Caller: caller})
}

// appendOnce appends block after trimming the file end, unless marker is already there.
func appendOnce(file, marker, block, caller string) (string, error) {
	return whole(file, caller, func(c string) string {
		if strings.Contains(c, marker) {
			return c
		}
		return strings.TrimRight(c, " \t\r\n") + "\n" + block
	})
}

func configRoot(a api.ApiAppData) error {
	s, c := a.AppNameSnake, a.AppNameCamel
	_, err := fsgen.Inject(filepath.Join(a.UmbrellaDir, "config/config.exs"), []fsgen.Injection{
		{Kind: fsgen.Replace, Fn: func(x string) string {
			if strings.Contains(x, "config :ithibati,") {
				return x
			}
			block := "# Recovery codes issued per batch (sign-up, OAuth sign-up, Account → Recovery codes)\nconfig :" + s + ", recovery_code_count: 12\n\n" +
				"# Passkeys, recovery codes, invitations and revocable sessions (ithibati)\nconfig :ithibati,\n  repo: " + c + ".AuthRepo,\n  user_schema: " +
				a.ApiNameCamel + ".Accounts.User,\n  users_key_type: :binary_id,\n  invitation_schema: " + a.ApiNameCamel + ".Accounts.Invitation\n\n"
			return strings.Replace(x, "config :logger, :default_formatter,", block+"config :logger, :default_formatter,", 1)
		}},
	}, fsgen.InjectOpts{Caller: "add_auth_config_root"})
	if err != nil {
		return err
	}
	_, err = whole(envConfig(a.UmbrellaDir, "prod"), "add_auth_config_root", func(x string) string {
		if strings.Contains(x, "initial_claim") {
			return x
		}
		return strings.TrimRight(x, " \t\r\n") + "\n\n# The first account claims the instance (and the \"invitations\" tag) only with a\n# passkey and the code from `mix " +
			s + "_" + a.ApiNameSnake + ".setup_code`. Other envs: first sign-up wins.\nconfig :ithibati, initial_claim: :operator_code\n"
	})
	return err
}

var compilerRe = fsgen.MustRe(`(defp build_uis|def run)\(_args\) do\n([\s\S]*?)\n  end`, "m")

func customCompiler(a api.ApiAppData) (string, error) {
	return whole(filepath.Join(a.AppDir, a.AppNameSnake+"/lib/mix/tasks/custom_compiler.ex"), "add_auth_custom_compiler", func(c string) string {
		if strings.Contains(c, "Mix.env() == :test") {
			return c
		}
		m, _ := compilerRe.FindStringMatch(c)
		if m == nil {
			return c
		}
		head, body := m.GroupByNumber(1).String(), m.GroupByNumber(2).String()
		lines := strings.Split(body, "\n")
		for i, l := range lines {
			if l != "" {
				lines[i] = "  " + l
			}
		}
		repl := head + "(_args) do\n    if Mix.env() == :test do\n      IO.puts(\"Skipping custom compiler steps in test environment\")\n      {:ok, []}\n    else\n" +
			strings.Join(lines, "\n") + "\n    end\n  end"
		return strings.Replace(c, m.String(), repl, 1)
	})
}

// dockerConfig: the auth endpoint in the docker env; its database config comes from add_db auth.
func dockerConfig(a api.ApiAppData) (string, error) {
	key := "config :" + a.AppNameSnake + "_auth, " + a.ApiNameCamel + ".Endpoint,"
	return whole(envConfig(a.UmbrellaDir, "docker"), "add_auth_docker_config", func(c string) string {
		if strings.Contains(c, key) {
			return c
		}
		return strings.TrimRight(c, " \t\r\n") + "\n\n" + key + "\n  http: [ip: {0, 0, 0, 0}, port: 4001],\n  check_origin: false,\n  debug_errors: true,\n  secret_key_base: \"" + randomHex(32) + "\"\n"
	})
}

// escapeRepl keeps $ literal in a replacement string.
func escapeRepl(s string) string { return strings.ReplaceAll(s, "$", "$$") }

func testConfig(a api.ApiAppData) (string, error) {
	s, c := a.AppNameSnake, a.AppNameCamel
	// The auth repo's test config comes from add_db auth
	env := a.ApiPortEnv
	if env == "" {
		env = "AUTH_PORT"
	}
	port := a.ApiPort
	if port == 0 {
		port = 4001
	}
	browser := "\n# BROWSER_TESTS=1 runs both servers for the Playwright passkey tests. The dev build of the\n# UI calls the auth app on " + env +
		", so the auth server takes that port then.\nbrowser_tests? = System.get_env(\"BROWSER_TESTS\") == \"1\"\n\nconfig :" + s + "_" + a.ApiNameSnake + ", " + a.ApiNameCamel +
		".Endpoint,\n  http: [ip: {127, 0, 0, 1}, port: if(browser_tests?, do: String.to_integer(System.get_env(\"" + env + "\", \"" + strconv.Itoa(port) +
		"\")), else: 4003)],\n  secret_key_base: \"" + randomB64(48) + "\",\n  server: browser_tests?\n\nconfig :" + s + "_web, " + c +
		"Web.Endpoint, server: browser_tests?, check_origin: false\n\n# runtime.exs puts the web endpoint on PORT (4000) in every environment.\nconfig :" + s +
		", CORSPlug, origin: [\"http://localhost:#{System.get_env(\"PORT\", \"4000\")}\", \"http://localhost:4002\"]\n\n# test_helper starts `playwright run-server` with node: on Windows the Erlang port\n# cannot execute the playwright CLI script directly.\nconfig :phoenix_test,\n  otp_app: :" +
		s + "_web,\n  endpoint: " + c + "Web.Endpoint,\n  playwright: [browser: :chromium, ws_endpoint: \"ws://127.0.0.1:3333/\"]\n"
	return fsgen.Inject(envConfig(a.UmbrellaDir, "test"), []fsgen.Injection{
		{Kind: fsgen.Replace, Fn: func(x string) string {
			if strings.Contains(x, "config :pbkdf2_elixir, :rounds, 1") {
				return x
			}
			return strings.Replace(x, "import Config\n", "import Config\n\n# Only in tests, remove the complexity from the password hashing algorithm\nconfig :pbkdf2_elixir, :rounds, 1\n\n", 1)
		}},
		{Kind: fsgen.Replace, Fn: func(x string) string {
			if strings.Contains(x, "config :phoenix_test") {
				return x
			}
			return strings.TrimRight(x, " \t\r\n") + "\n" + browser
		}},
	}, fsgen.InjectOpts{Caller: "add_auth_test_config"})
}

const runtimeKeysMarker = "# OAuth sign in (external_service_keys/oauth.exs)"
const runtimeEmailMarker = "# Email (external_service_keys/email.exs)"

func runtimeKeys(a api.ApiAppData) (string, error) {
	block := "\n" + runtimeKeysMarker + ": a provider shows once its client ID and secret resolve\nconfig :" + a.Name() + ", oauth: keys.(:oauth)\n"
	return whole(filepath.Join(a.UmbrellaDir, "config", "runtime.exs"), "add_auth_keys", func(c string) string {
		if strings.Contains(c, runtimeKeysMarker) {
			return c
		}
		return rep(c, keysLine, "", "$1"+escapeRepl(block))
	})
}

const (
	keysLine              = `(_ = \{key, keys[^}]*\}\n)`
	runtimeApiTokenMarker = "# API access tokens (external_service_keys/api_token.exs)"
)

// runtimeApiToken: the signing seed for ApiToken; outside prod a blank seed falls back to a fixed one.
func runtimeApiToken(a api.ApiAppData) (string, error) {
	block := "\n" + runtimeApiTokenMarker + ": prod needs its own signing seed\napi_token_seed =\n  key.(:api_token, :api_token, :signing_seed) ||\n    (config_env() != :prod &&\n       Base.url_encode64(:crypto.hash(:sha256, \"" + a.AppNameSnake +
		" development api token seed\"), padding: false)) ||\n    raise(\"API_TOKEN_SIGNING_SEED is missing: set it in Infisical or config/prod/external_service_keys/api_token.exs\")\n\nconfig " + a.AuthAppAtom + ", " + a.ApiNameCamel + ".Accounts.ApiToken, seed: api_token_seed, ttl: 900\n"
	return whole(filepath.Join(a.UmbrellaDir, "config", "runtime.exs"), "add_auth_keys", func(c string) string {
		if strings.Contains(c, runtimeApiTokenMarker) {
			return c
		}
		return rep(c, keysLine, "", "$1"+escapeRepl(block))
	})
}

func runtimeEmail(a api.ApiAppData) (string, error) {
	app, camel := a.AppNameSnake, a.AppNameCamel
	block := "\n" + runtimeEmailMarker + ": an API key switches the mailer to\n# that provider. Without one, dev and docker deliver to Mailpit (:mailpit_url),\n# tests keep Swoosh.Adapters.Test and prod only logs emails.\nemail = &key.(:email, :email, &1)\nmailpit_url = Application.get_env(:" + app + ", :mailpit_url)\n\ncond do\n  config_env() == :test ->\n    :ok\n\n  email.(:api_key) ->\n    config :" +
		app + ", " + camel + ".Mailer,\n      [adapter: Module.concat(Swoosh.Adapters, Macro.camelize(email.(:provider) || \"postmark\"))] ++\n        for(name <- [:api_key, :domain], email.(name), do: {name, email.(name)})\n\n    config :swoosh, :api_client, Swoosh.ApiClient.Req\n\n  mailpit_url ->\n    config :" +
		app + ", " + camel + ".Mailer, adapter: Swoosh.Adapters.Mailpit, base_url: mailpit_url\n    config :swoosh, :api_client, Swoosh.ApiClient.Req\n\n  true ->\n    config :" +
		app + ", " + camel + ".Mailer, adapter: Swoosh.Adapters.Logger\n    config :swoosh, :api_client, false\nend\n\n# enabled: whether features that need email (like email sign-in codes) are offered\nconfig :" +
		app + ", :email,\n  enabled: config_env() != :prod or !!email.(:api_key),\n  from: {email.(:from_name) || \"" + camel + "\", email.(:from_address) || \"contact@example.com\"}\n"
	return whole(filepath.Join(a.UmbrellaDir, "config", "runtime.exs"), "add_auth_email", func(c string) string {
		if strings.Contains(c, runtimeEmailMarker) {
			return c
		}
		return rep(c, keysLine, "", "$1"+escapeRepl(block))
	})
}

func envEmail(a api.ApiAppData) error {
	s, c := a.AppNameSnake, a.AppNameCamel
	blocks := [][2]string{
		{"dev", "\n# Email: without an email key, mail goes to Mailpit at http://localhost:" + mailpitUIPort + ".\n# The web endpoint downloads (once) and runs it in dev only.\nconfig :" + s + ", :mailpit_url, \"http://localhost:" + mailpitUIPort + "\"\n\nconfig :" + s + "_web, " + c + "Web.Endpoint,\n  watchers: [mailpit: {" + c + ".Mailpit, :install_and_run, []}]\n"},
		{"docker", "\n# Email: without an email key, mail goes to the " + s + "_mailpit compose service\n# (inbox at http://localhost:" + mailpitUIPort + ").\nconfig :" + s + ", :mailpit_url, \"http://" + s + "_mailpit:" + mailpitUIPort + "\"\n"},
		{"test", "\n# Email: tests capture mail in the process (Swoosh.TestAssertions); nothing is sent\nconfig :" + s + ", " + c + ".Mailer, adapter: Swoosh.Adapters.Test\nconfig :swoosh, :api_client, false\n"},
	}
	for _, b := range blocks {
		if _, err := appendOnce(envConfig(a.UmbrellaDir, b[0]), "# Email:", b[1], "add_auth_email"); err != nil {
			return err
		}
	}
	return nil
}

func require2fa(a api.ApiAppData) error {
	block := "\n# Two-factor for every account: when true, email codes count as on for everyone\n# (they can also use an authenticator app), sign-in always asks for a second factor,\n# and new or changed emails must be verified. Accounts keep their own settings for\n# when this is turned off again.\nconfig :" + a.AppNameSnake + ", require_2fa: false\n"
	for _, env := range configEnvs {
		if _, err := appendOnce(envConfig(a.UmbrellaDir, env), "require_2fa:", block, "add_auth_require_2fa"); err != nil {
			return err
		}
	}
	return nil
}

var (
	apiPipeline = `(pipeline :api do\s*\n\s*plug\(:accepts, \["json"\]\)\n)`
	// A live entity's stream pipeline, when gen made one before add_auth ran
	ssePipeline = `(pipeline :sse do\s*\n\s*plug\(:sse_token\)\n)`
	openConnect = `def connect\(_params, socket, _connect_info\) do\s*\{:ok, socket\}\s*end`
)

func webApiAuth(a api.ApiAppData) error {
	authApp := a.AppNameSnake + "_" + a.ApiNameSnake
	plug := a.AppNameCamel + "Web.Plugs.ApiAuth"
	appDep := `(\{:` + q(a.AppNameSnake) + `, in_umbrella: true\},\n)`
	edits := []struct {
		file, marker, pattern string
		apply                 func(string) string
	}{
		{filepath.Join(a.WebDir, "mix.exs"), "{:" + authApp + ", in_umbrella: true}", appDep, func(c string) string {
			return rep(c, appDep, "", "$1      {:"+authApp+", in_umbrella: true},\n")
		}},
		{filepath.Join(a.WebDir, "lib/"+a.AppNameSnake+"_web/router.ex"), plug, apiPipeline, func(c string) string {
			c = rep(c, apiPipeline, "", "$1    plug("+plug+")\n")
			return rep(c, ssePipeline, "", "$1    plug("+plug+")\n")
		}},
		{filepath.Join(a.WebDir, "lib/channels/user_socket.ex"), plug, openConnect, func(c string) string {
			c = rep(c, openConnect, "", "def connect(params, socket, _connect_info) do\n    case "+plug+".user_from_token(params[\"token\"]) do\n      nil -> :error\n      user -> {:ok, socket |> assign(:current_user, user) |> assign(:token, params[\"token\"])}\n    end\n  end")
			return rep(c, `def id\(_socket\), do: nil`, "", "# Ithibati broadcasts \"disconnect\" here when this session is revoked or expires.\n  def id(%{assigns: %{token: token}}), do: "+plug+".socket_id(token)")
		}},
	}
	for _, e := range edits {
		_, err := whole(e.file, "add_auth_web_api_auth", func(c string) string {
			if strings.Contains(c, e.marker) || !fsgen.Test(e.pattern, "", c) {
				return c
			}
			return e.apply(c)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

var authUIDeps = map[string]string{
	"antd":                              "^5.29.3",
	"@ant-design/icons":                 "^5.6.1",
	"@ant-design/v5-patch-for-react-19": "^1.0.3",
	"ithibati":                          "file:../deps/ithibati",
}

// uiDependencies ports add_auth_ui_dependencies: merged, key-sorted deps in apps/package.json.
func uiDependencies(a api.ApiAppData) error {
	file := filepath.Join(a.AppDir, "package.json")
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	pkg, err := ojson.Parse(raw)
	if err != nil {
		return err
	}
	merge := func(key string, add [][2]string) {
		deps := pkg.Obj(key)
		for _, kv := range add {
			deps.Set(kv[0], kv[1])
		}
		sort.SliceStable(deps, func(i, j int) bool { return localeLess(deps[i].K, deps[j].K) })
		pkg.SetRaw(key, deps)
	}
	merge("dependencies", [][2]string{
		{"antd", "^5.29.3"},
		{"@ant-design/icons", "^5.6.1"},
		{"@ant-design/v5-patch-for-react-19", "^1.0.3"},
		{"ithibati", "file:../deps/ithibati"},
	})
	merge("devDependencies", [][2]string{{"playwright", "1.64.1"}})
	fsgen.Track(file, "add_auth_ui_dependencies")
	return os.WriteFile(file, append(pkg.Marshal(), byte(10)), 0o644)
}

// localeLess approximates String.localeCompare for npm names: punctuation sorts before letters.
func localeLess(a, b string) bool {
	key := func(s string) string {
		return strings.Map(func(r rune) rune {
			if strings.ContainsRune("@/-._", r) {
				return ' '
			}
			return r
		}, strings.ToLower(s))
	}
	if ka, kb := key(a), key(b); ka != kb {
		return ka < kb
	}
	return a < b
}
