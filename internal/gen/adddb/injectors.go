package adddb

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/tmpl"
)

// Ports injectors/add_db/index.ts. Every injection returns the content unchanged when its part
// is already there, so add_db can run again over the same project.

func exists(p string) bool { _, err := os.Stat(p); return p != "" && err == nil }

func injectIf(file string, fn func(string) string, caller string) (string, error) {
	if !exists(file) {
		return "", nil
	}
	return fsgen.Inject(file, []fsgen.Injection{{Kind: fsgen.Replace, Fn: fn}}, fsgen.InjectOpts{Caller: caller})
}

func repoConfigKey(d DbAppData) string { return "config :" + d.OtpApp + ", " + d.Repo + "," }

func trimEnd(s string) string { return strings.TrimRightFunc(s, unicode.IsSpace) }

var (
	q            = regexp.QuoteMeta
	appsListRe   = regexp.MustCompile(`apps:\s*\[([^\]]*)\]`)
	testAliasRe  = regexp.MustCompile(`"test\.db": \[`)
	setupRe      = regexp.MustCompile(`(\n(\s*)setup: \["deps\.get"[^\]]*\])`)
	quietRe      = regexp.MustCompile(`("ecto\.(?:create|migrate) --quiet[^"]*)"`)
	depsOpenRe   = regexp.MustCompile(`(defp deps do\s*\n\s*\[)`)
	endpointRe   = regexp.MustCompile(`(\n# Configures the endpoint|\nconfig :logger)`)
	loggerRe     = regexp.MustCompile(`(\nconfig :logger)`)
	prodRe       = regexp.MustCompile(`\nif config_env\(\) == :prod do\n`)
	helperRe     = regexp.MustCompile(`(\ndb = fn prefix ->\n[\s\S]*?\nend\n(?:if Code\.ensure_loaded\?[^\n]*\n)*)`)
	exunitRe     = regexp.MustCompile(`(ExUnit\.start\([^\n]*\)\n)`)
	setupTagsRe  = regexp.MustCompile(`setup _tags do\n`)
	reloaderRe   = regexp.MustCompile(`(\n(\s*)plug\(?Phoenix\.CodeReloader\)?\n)`)
	trailingWsRe = regexp.MustCompile(`\s*$`)
	vmMetricsRe  = regexp.MustCompile(`\n( *(?:# VM Metrics\n *)?summary\("vm\.memory\.total")`)
	phxEndRe     = regexp.MustCompile(`(<!-- phoenix:phoenix-end -->)(\r?\n)`)
)

// testAlias: mix test runs only tests that need no database. An app's test.db alias creates and
// migrates each database its tests use, named with -r, then runs every test, :db ones included.
const testAlias = `"test.db": [fn _ -> System.put_env("IMM_TEST_DB", "true") end, "ecto.create --quiet", "ecto.migrate --quiet", "test --include db"]`

var preferredEnvsRe = regexp.MustCompile(`preferred_envs: \[`)

func withTestDbEnv(content string) string {
	if strings.Contains(content, `"test.db": :test`) {
		return content
	}
	return components.ReplaceFirst(preferredEnvsRe, content, `preferred_envs: ["test.db": :test, `)
}

// inject_db_to_umbrella_mix: apps: [:my_app, :my_app_web] gets the database app.
func InjectDbToUmbrellaMix(d DbAppData) (string, error) {
	return injectIf(filepath.Join(d.UmbrellaDir, "mix.exs"), func(content string) string {
		return components.ReplaceFirstFunc(appsListRe, withTestDbEnv(content), func(g []string) string {
			if strings.Contains(g[1], ":"+d.OtpApp) {
				return g[0]
			}
			apps := []string{}
			for _, a := range strings.Split(g[1], ",") {
				if a = strings.TrimSpace(a); a != "" {
					apps = append(apps, a)
				}
			}
			return "apps: [" + strings.Join(append(apps, ":"+d.OtpApp), ", ") + "]"
		})
	}, "inject_db_to_umbrella_mix")
}

func withTestAlias(content string) string {
	if testAliasRe.MatchString(content) {
		return content
	}
	return components.ReplaceFirstFunc(setupRe, content, func(g []string) string { return g[1] + ",\n" + g[2] + testAlias })
}

// withTestRepo: an app's test alias creates and migrates each database its tests use, with -r.
func withTestRepo(repo string) func(string) string {
	has := regexp.MustCompile(`-r ` + q(repo) + `\b`)
	return func(content string) string {
		if has.MatchString(content) {
			return content
		}
		return quietRe.ReplaceAllStringFunc(withTestAlias(content), func(m string) string {
			return strings.TrimSuffix(m, `"`) + " -r " + repo + `"`
		})
	}
}

func withDbDep(otpApp string) func(string) string {
	return func(content string) string {
		if strings.Contains(content, "{:"+otpApp+", in_umbrella: true}") {
			return content
		}
		return components.ReplaceFirstFunc(depsOpenRe, content, func(g []string) string {
			return g[1] + "\n      {:" + otpApp + ", in_umbrella: true},"
		})
	}
}

func InjectDbDep(d DbAppData, appDir string) (string, error) {
	return injectIf(filepath.Join(appDir, "mix.exs"), func(c string) string {
		return withTestRepo(d.Repo)(withDbDep(d.OtpApp)(c))
	}, "inject_db_dep")
}

func withEctoRepos(d DbAppData) func(string) string {
	has := regexp.MustCompile(`config :` + q(d.OtpApp) + `,\s*ecto_repos:`)
	return func(content string) string {
		if has.MatchString(content) {
			return content
		}
		return components.ReplaceFirstFunc(endpointRe, content, func(g []string) string {
			return "\nconfig :" + d.OtpApp + ",\n  ecto_repos: [" + d.Repo + "]\n" + g[1]
		})
	}
}

var adapterModule = map[string]string{"time_series": "TimeSeries", "vector": "Vector"}

// withAdapterRepos: the first database with an aspect backs that aspect's adapter.
func withAdapterRepos(d DbAppData) func(string) string {
	return func(content string) string {
		for _, aspect := range d.Aspects {
			key := "config :" + d.AppNameSnake + ", " + d.AppNameCamel + "." + adapterModule[aspect] + ","
			if strings.Contains(content, key) {
				continue
			}
			content = components.ReplaceFirstFunc(loggerRe, content, func(g []string) string {
				return "\n# " + aspect + " adapter: another store needs only adapter: <module>\n" + key + " repo: " + d.Repo + "\n" + g[1]
			})
		}
		return content
	}
}

func InjectDbConfigRoot(d DbAppData) (string, error) {
	return injectIf(filepath.Join(d.UmbrellaDir, "config/config.exs"), func(c string) string {
		return withAdapterRepos(d)(withEctoRepos(d)(c))
	}, "inject_db_config_root")
}

// InjectDbComponent: components: [..., auth_db: {:my_app_auth_db, db: [:vector]}].
func InjectDbComponent(d DbAppData) (string, error) {
	atoms := make([]string, len(d.Aspects))
	for i, a := range d.Aspects {
		atoms[i] = ":" + a
	}
	value := "{:" + d.OtpApp + ", db: [" + strings.Join(atoms, ", ") + "]}"
	return components.InjectComponentToConfig(d.AppData, d.Component, d.OtpApp, value)
}

// tuning: SQLite tuning for added databases; the main one keeps phx.new's.
func tuning(d DbAppData) string {
	if d.Main {
		return ""
	}
	return dbFor(d.Database).authRepoTuning
}

func blockVars(d DbAppData) tmpl.Vars {
	return tmpl.Vars{"Name": d.Name, "key": repoConfigKey(d), "authRepoTuning": tuning(d), "AppNameSnake": d.AppNameSnake, "OtpApp": d.OtpApp}
}

func devBlock(d DbAppData) string {
	return render("dev_block", tmpl.Merge(blockVars(d), tmpl.Vars{"connection": dbFor(d.Database).connection(d.OtpApp)}))
}

func testBlock(d DbAppData) string {
	name := d.OtpApp + `_test#{System.get_env("MIX_TEST_PARTITION")}`
	return render("test_block", tmpl.Merge(blockVars(d), tmpl.Vars{"connection": dbFor(d.Database).connection(name), "testPoolSize": dbFor(d.Database).testPoolSize}))
}

func appendOnce(d DbAppData, block string) func(string) string {
	return func(content string) string {
		if strings.Contains(content, repoConfigKey(d)) {
			return content
		}
		return trimEnd(content) + "\n" + block
	}
}

func InjectDbEnvConfigs(d DbAppData) error {
	blocks := map[string]string{
		"dev":    devBlock(d),
		"test":   testBlock(d),
		"docker": render("docker_block", blockVars(d)),
		"prod":   render("prod_block", blockVars(d)),
	}
	steps := []cmdutil.Step{}
	for _, env := range []string{"dev", "test", "docker", "prod"} {
		steps = append(steps, func() (string, error) {
			return injectIf(envConfigFile(d.UmbrellaDir, env), appendOnce(d, blocks[env]), "inject_db_"+env+"_config")
		})
	}
	return cmdutil.Parallel(steps...)
}

func runtimeLine(d DbAppData) string {
	return "if Code.ensure_loaded?(" + d.Repo + "), do: config(:" + d.OtpApp + ", " + d.Repo + ", db.(\"" + d.EnvPrefix + "\"))\n"
}

// withRuntimeHelper: the helper goes once, just before the prod-only block.
func withRuntimeHelper(d DbAppData) func(string) string {
	return func(content string) string {
		if strings.Contains(content, "ImmReleaseManager.Db.config(") {
			return content
		}
		return components.ReplaceFirstFunc(prodRe, content, func(g []string) string {
			return "\n" + render("runtime_db_helper", tmpl.Vars{"AppNameCamel": d.AppNameCamel}) + g[0]
		})
	}
}

func withRuntimeLine(d DbAppData) func(string) string {
	return func(content string) string {
		if strings.Contains(content, "config(:"+d.OtpApp+", "+d.Repo+",") {
			return content
		}
		return components.ReplaceFirstFunc(helperRe, content, func(g []string) string { return g[0] + runtimeLine(d) })
	}
}

func InjectDbRuntimeConfig(d DbAppData) (string, error) {
	return injectIf(filepath.Join(d.UmbrellaDir, "config/runtime.exs"), func(c string) string {
		return withRuntimeLine(d)(withRuntimeHelper(d)(c))
	}, "inject_db_runtime_config")
}

// withDatabaseGroups: the shared database group once, then one group per database.
func withDatabaseGroups(d DbAppData) func(string) string {
	return func(content string) string {
		return withConnectionGroup(databaseGroup(d.EnvPrefix))(withConnectionGroup(sharedDatabaseGroup)(content))
	}
}

func injectDbConnection(d DbAppData, env string) (string, error) {
	file := envConnectionFile(d.UmbrellaDir, env, "databases")
	if exists(file) {
		return injectIf(file, withDatabaseGroups(d), "inject_db_connections")
	}
	return genDatabasesConnection(d, env)
}

func InjectDbConnections(d DbAppData) error {
	steps := []cmdutil.Step{}
	for _, env := range configEnvs {
		steps = append(steps, func() (string, error) { return injectDbConnection(d, env) })
	}
	return cmdutil.Parallel(steps...)
}

// --- the main database also brings what phx.new adds with Ecto ---

// sandboxBlock: the sandbox starts only when :db tests run (mix test.db), so mix test needs no database.
func sandboxBlock(repo string) string {
	return "\nif :db in ExUnit.configuration()[:include] do\n  Ecto.Adapters.SQL.Sandbox.mode(" + repo + ", :manual)\nend\n"
}

func withSandbox(repo string) func(string) string {
	return func(content string) string {
		if strings.Contains(content, "Sandbox.mode("+repo+",") {
			return content
		}
		return components.ReplaceFirstFunc(exunitRe, content, func(g []string) string { return g[1] + sandboxBlock(repo) })
	}
}

var usingQuoteRe = regexp.MustCompile(`  using do\n    quote do\n`)

func withConnCaseDb(appCamel string) func(string) string {
	return func(content string) string {
		if strings.Contains(content, "DataCase.setup_sandbox") {
			return content
		}
		content = components.ReplaceFirst(usingQuoteRe, content, "  using opts do\n    db = Keyword.get(opts, :db, true)\n\n    quote do\n      if unquote(db), do: @moduletag(:db)\n\n")
		return components.ReplaceFirstFunc(setupTagsRe, content, func(_ []string) string {
			return "setup tags do\n    if tags[:db], do: " + appCamel + ".DataCase.setup_sandbox(tags)\n"
		})
	}
}

var errorJSONConnCaseRe = regexp.MustCompile(`(use \w+\.ConnCase, async: true)\n`)

func withErrorJsonNoDb(content string) string {
	return components.ReplaceFirstFunc(errorJSONConnCaseRe, content, func(g []string) string { return g[1] + ", db: false\n" })
}

func withRepoStatus(otpApp string) func(string) string {
	return func(content string) string {
		if strings.Contains(content, "Phoenix.Ecto.CheckRepoStatus") {
			return content
		}
		return components.ReplaceFirstFunc(reloaderRe, content, func(g []string) string {
			return g[1] + g[2] + "plug Phoenix.Ecto.CheckRepoStatus, otp_app: :" + otpApp + "\n"
		})
	}
}

func withPhoenixEcto(content string) string {
	if strings.Contains(content, ":phoenix_ecto") {
		return content
	}
	return components.ReplaceFirstFunc(depsOpenRe, content, func(g []string) string { return g[1] + "\n      {:phoenix_ecto, \"~> 4.5\"}," })
}

// withEctoErrors: Ecto's changeset messages, appended to the web app's gettext errors.
func withEctoErrors(messages, gap string) func(string) string {
	return func(content string) string {
		if strings.Contains(content, "## From Ecto.") {
			return content
		}
		return components.ReplaceFirst(trailingWsRe, content, "\n") + gap + messages
	}
}

func withRepoMetrics(app string) func(string) string {
	return func(content string) string {
		if strings.Contains(content, `"`+app+`.repo.query.`) {
			return content
		}
		return components.ReplaceFirstFunc(vmMetricsRe, content, func(g []string) string {
			return "\n" + render("repo_metrics", tmpl.Vars{"app": app}) + g[1]
		})
	}
}

func withEctoRules(content string) string {
	if strings.Contains(content, "<!-- phoenix:ecto-start -->") {
		return content
	}
	return components.ReplaceFirstFunc(phxEndRe, content, func(g []string) string {
		nl := g[2]
		return g[1] + nl + nl + strings.Join(strings.Split(render("ecto_agents_rules", nil), "\n"), nl) + nl
	})
}

func InjectMainDbExtras(d DbAppData) error {
	web := d.AppNameSnake + "_web"
	gettext := filepath.Join(d.WebDir, "priv/gettext")
	agents := ""
	for _, f := range []string{filepath.Join(d.UmbrellaDir, "AGENTS.md"), filepath.Join(d.UmbrellaDir, ".agents/AGENTS.md")} {
		if exists(f) {
			agents = f
			break
		}
	}
	webMix := func(c string) string { return withTestRepo(d.Repo)(withPhoenixEcto(c)) }
	type inj struct {
		file   string
		fn     func(string) string
		caller string
	}
	list := []inj{
		{filepath.Join(d.WebDir, "mix.exs"), webMix, "inject_db_web_mix"},
		{filepath.Join(gettext, "errors.pot"), withEctoErrors(render("ecto_errors", nil), ""), "inject_db_gettext"},
		{filepath.Join(gettext, "en/LC_MESSAGES/errors.po"), withEctoErrors(render("ecto_errors", nil), "\n"), "inject_db_gettext"},
		{filepath.Join(d.WebDir, "lib", web, "telemetry.ex"), withRepoMetrics(d.AppNameSnake), "inject_db_telemetry"},
		{agents, withEctoRules, "inject_db_agents_rules"},
		{filepath.Join(d.LibDir, "test/test_helper.exs"), withSandbox(d.Repo), "inject_db_sandbox"},
		{filepath.Join(d.WebDir, "test/test_helper.exs"), withSandbox(d.Repo), "inject_db_sandbox"},
		{filepath.Join(d.WebDir, "test/support/conn_case.ex"), withConnCaseDb(d.AppNameCamel), "inject_db_conn_case"},
		{filepath.Join(d.WebDir, "test", web, "controllers", "error_json_test.exs"), withErrorJsonNoDb, "inject_db_error_json_test"},
		{filepath.Join(d.WebDir, "lib", web, "endpoint.ex"), withRepoStatus(d.OtpApp), "inject_db_repo_status"},
	}
	steps := []cmdutil.Step{}
	for _, i := range list {
		steps = append(steps, func() (string, error) { return injectIf(i.file, i.fn, i.caller) })
	}
	return cmdutil.Parallel(steps...)
}
