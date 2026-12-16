package auth

// Ports injectors/add_auth/add_auth_app_auth.ts, add_auth_accounts_config.ts and
// add_auth_security_runtime.ts, plus utils/edit_once.ts and injectors/shared/whole_file.ts.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/gen/api"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
)

// authApi is add_payments' AUTH_API: the auth app's name and module prefix.
var authApi = struct{ ApiNameSnake, ApiNameCamel string }{"auth", "AuthWeb"}

const (
	adminComponent = "admin"
	appAuthCaller  = "add_auth_app_auth"
)

var (
	appApiPipeline = `pipeline :api do\s*\n\s*plug\(:accepts, \["json"\]\)\n`
	appSsePipeline = `(pipeline :sse do\s*\n)(\s*plug\(:sse_token\)\n)?(\s*end\n)(\s*defp sse_token\(conn, _opts\) do[\s\S]*?\n  end\n)?`
	appSocket      = `socket\(?"\/socket", ([\w.]+\.UserSocket),\s*websocket: true,\s*longpoll: false\s*\)?`
	appOpenSocket  = `def connect\(_params, socket, _connect_info\) do\s*\{:ok, socket\}\s*end(\s*)def id\(_socket\), do: nil`
)

// editOnce ports utils/edit_once: skipped when marker is there; an error when anchor is missing.
// The first anchor match is replaced by replace(match), literally.
func editOnce(file, marker, anchor string, replace func(string) string, caller string) error {
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	content := string(raw)
	if strings.Contains(content, marker) {
		return nil
	}
	m, _ := fsgen.MustRe(anchor, "").FindStringMatch(content)
	if m == nil {
		return fmt.Errorf("%s: could not find /%s/ in %s", caller, anchor, file)
	}
	start, end := byteIndex(content, m.Index), byteIndex(content, m.Index+m.Length)
	return os.WriteFile(file, []byte(content[:start]+replace(m.String())+content[end:]), 0o644)
}

// byteIndex turns regexp2's rune index into a byte index.
func byteIndex(s string, runes int) int {
	i := 0
	for b := range s {
		if i == runes {
			return b
		}
		i++
	}
	return len(s)
}

func editOnceIfPresent(file, marker, anchor string, replace func(string) string, caller string) error {
	if !exists(file) {
		return nil
	}
	return editOnce(file, marker, anchor, replace, caller)
}

func editOnceIfMatches(file, marker, anchor string, replace func(string) string, caller string) error {
	raw, err := os.ReadFile(file)
	if err != nil || !fsgen.Test(anchor, "", string(raw)) {
		return nil
	}
	return editOnce(file, marker, anchor, replace, caller)
}

// AppAuth ports add_auth_app_auth: puts an umbrella app behind the auth app (its api and sse
// pipelines run ApiAuth, its /socket reads the access cookie through SocketAuth, it depends on
// the auth app). The admin app also requires the "admin" access tag.
func AppAuth(a appdata.AppData, name string) error {
	auth := authApi.ApiNameCamel
	plug := auth + ".Plugs.ApiAuth"
	app := a.AppNameSnake + "_" + name
	dir := filepath.Join(a.AppDir, app)
	mix, router := filepath.Join(dir, "mix.exs"), filepath.Join(dir, "lib/"+app+"/router.ex")
	endpoint, socket := filepath.Join(dir, "lib/"+app+"/endpoint.ex"), filepath.Join(dir, "lib/channels/user_socket.ex")
	authDep := "{:" + a.AppNameSnake + "_" + authApi.ApiNameSnake + ", in_umbrella: true}"
	coreDep := `\{:` + a.AppNameSnake + `, in_umbrella: true\},?\n`
	isAuth, isAdmin := name == authApi.ApiNameSnake, name == adminComponent
	tags, access, who := "", "", "signed-in users only"
	if isAdmin {
		tags = `, tags: ["` + adminComponent + `"]`
		access = "    plug(" + auth + ".Plugs.RequireAccess, tag: :" + adminComponent + ")\n"
		who = `signed-in admins only (the "` + adminComponent + `" access tag)`
	}
	edits := []func() error{
		func() error {
			return editOnceIfPresent(endpoint, auth+".SocketAuth", appSocket, func(m string) string {
				return fsgen.JSReplace(fsgen.MustRe(appSocket, ""), "", m, `socket("/socket", $1, `+auth+`.SocketAuth.socket_options())`)
			}, appAuthCaller)
		},
		func() error {
			return editOnceIfPresent(socket, auth+".SocketAuth", appOpenSocket, func(m string) string {
				return "def connect(params, socket, connect_info),\n    do: " + auth + ".SocketAuth.connect(params, socket, connect_info" + tags + ")" +
					fsgen.JSReplace(fsgen.MustRe(appOpenSocket, ""), "", m, "$1") + "def id(socket), do: " + auth + ".SocketAuth.id(socket)"
			}, appAuthCaller)
		},
		func() error {
			return editOnceIfMatches(socket, "/socket: "+who, `\/socket: accepts every connection`, func(string) string {
				return "/socket: " + who + ", by the HttpOnly access cookie (see " + auth + ".SocketAuth)"
			}, appAuthCaller)
		},
	}
	if !isAuth {
		edits = append([]func() error{
			func() error {
				return editOnceIfPresent(mix, authDep, coreDep, func(m string) string { return m + "      " + authDep + ",\n" }, appAuthCaller)
			},
			func() error {
				return editOnceIfPresent(router, plug+")\n", appApiPipeline, func(m string) string { return m + "    plug(" + plug + ")\n" + access }, appAuthCaller)
			},
			func() error {
				return editOnceIfMatches(router, "pipeline :sse do\n    plug("+plug+")", appSsePipeline, func(m string) string {
					return fsgen.JSReplace(fsgen.MustRe(appSsePipeline, ""), "", m, "$1    plug("+plug+")\n$3")
				}, appAuthCaller)
			},
		}, edits...)
	}
	for _, e := range edits {
		if err := e(); err != nil {
			return err
		}
	}
	return nil
}

// AppsAuth ports add_auth_apps_auth: AppAuth on every elixir component the project declares.
func AppsAuth(a appdata.AppData) error {
	for _, c := range components.GetComponents(a) {
		if c.Kind != "elixir" {
			continue
		}
		if err := AppAuth(a, c.Name); err != nil {
			return err
		}
	}
	return nil
}

// accountsConfig ports add_auth_accounts_config: account nesting depth and personal accounts, per env.
func accountsConfig(a appdata.AppData) error {
	block := "\n# Accounts nest at most this many levels deep\nconfig :" + a.AppNameSnake + ", account_max_depth: 10\n\n# When true, every new user gets a personal top-level account at sign-up\nconfig :" +
		a.AppNameSnake + ", auto_create_account: true\n"
	for _, env := range configEnvs {
		file := envConfig(a.UmbrellaDir, env)
		if !exists(file) {
			continue
		}
		if _, err := appendOnce(file, "account_max_depth:", block, "add_auth_accounts_config"); err != nil {
			return err
		}
	}
	return nil
}

const securityProd = "if config_env() == :prod do\n"

// securityRuntime ports add_auth_security_runtime: SecurityEnv applied in runtime.exs, before phx.new's prod block.
func securityRuntime(a appdata.AppData) error {
	c := a.AppNameCamel
	config := "System.get_env()\n|> Map.put(\n  \"OAUTH_TOKEN_KEY\",\n  " + c + ".Secrets.env(\"OAUTH_TOKEN_KEY\") || System.get_env(\"OAUTH_TOKEN_KEY\")\n)\n|> " + c +
		".SecurityEnv.config(\n  key_required: config_env() == :prod and Code.ensure_loaded?(" + c + ".AuthRepo)\n)\n|> Enum.each(fn {app, settings} -> config(app, settings) end)\n"
	_, err := whole(filepath.Join(a.UmbrellaDir, "config", "runtime.exs"), "add_auth_security_runtime", func(x string) string {
		if strings.Contains(x, c+".SecurityEnv.config(") || !strings.Contains(x, securityProd) {
			return x
		}
		return strings.Replace(x, securityProd, config+"\n"+securityProd, 1)
	})
	return err
}

// add_api runs add_auth_app_auth when the project already has the auth app; api cannot import
// this package (it imports api), so it is wired here.
func init() { api.JoinExistingAuthApp = AppAuth }
