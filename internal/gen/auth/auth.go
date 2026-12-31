package auth

import (
	"errors"
	"github.com/Macioa/imm_stack_install/internal/knowngood"

	"fmt"
	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Macioa/imm_stack_install/internal/appdata"
	"github.com/Macioa/imm_stack_install/internal/authui"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/gen/api"
	"github.com/Macioa/imm_stack_install/internal/gen/components"
	"github.com/Macioa/imm_stack_install/internal/gen/initdocker"
	"github.com/Macioa/imm_stack_install/internal/history"
	"github.com/Macioa/imm_stack_install/internal/home"
	"github.com/Macioa/imm_stack_install/internal/logx"
	"github.com/Macioa/imm_stack_install/internal/run"
	"github.com/Macioa/imm_stack_install/internal/snapshot"
)

// SentinelPort is the port the bundler ran -add_auth with.
const SentinelPort = "47913"

var migrationRe = regexp.MustCompile(`(^|/)priv/[^/]+/migrations/(\d{14})_`)

// keysFile: never overwrite a keys file, it may already hold pasted secrets.
func keysFile(rel string) bool { return strings.Contains(rel, "/external_service_keys/") }

// writeFiles copies cached add_auth output: names, port and secrets renamed, migrations given
// timestamps from now in their original order, UI-dir files left to the UI wiring.
func writeFiles(a api.ApiAppData) error {
	m, err := snapshot.ReadManifest()
	if err != nil {
		return fmt.Errorf("no cached add_auth output, run `imm_stack_install -install`: %w", err)
	}
	r := snapshot.WithPairs(m, a.AppNameSnake, a.UmbrellaDir, SentinelPort, fmt.Sprint(a.ApiPort))
	root, files, err := snapshot.GenFiles(a.Database, "add_auth")
	if err != nil {
		return err
	}
	stamps, assets := newStamps(files), appdata.HasAssetStream(a.AppData)
	steps := []cmdutil.Step{}
	for _, f := range files {
		if strings.Contains(f, "/src/test/fakeAuthServer.tsx") {
			continue
		}
		rel := r.Replace(f)
		if !assets && assetStreamFile(a, rel) {
			continue
		}
		if AddDb != nil && rel == authDbMix(a) {
			continue
		}
		if mm := migrationRe.FindStringSubmatch(rel); mm != nil {
			rel = strings.Replace(rel, mm[2]+"_", stamps[mm[2]]+"_", 1)
		}
		dest := filepath.Join(a.UmbrellaDir, filepath.FromSlash(rel))
		if _, err := os.Stat(dest); err == nil && keysFile(rel) {
			continue
		}
		steps = append(steps, func() (string, error) {
			history.File(dest, "add_auth")
			return dest, snapshot.CopyFile(filepath.Join(root, f), dest, r)
		})
	}
	return cmdutil.Parallel(steps...)
}

// assetStreamFile: what add_auth_asset_stream writes, only for a project with <App>.AssetStream.
func assetStreamFile(a api.ApiAppData, rel string) bool {
	app := a.AppNameSnake + "_auth"
	return strings.HasPrefix(rel, "apps/"+app+"/lib/"+app+"/asset_stream/") || rel == "apps/"+app+"/test/"+app+"/asset_stream_test.exs"
}

// authDbMix is the auth database app's mix.exs. Its cached copy already had its packages moved to
// config :imm_dep_manager by the bundler's run, so add_db's own generator writes it instead: the
// packages then reach this project's config with every other app's.
func authDbMix(a api.ApiAppData) string {
	return "apps/" + a.AppNameSnake + "_" + a.ApiNameSnake + "_db/mix.exs"
}

// newStamps maps each cached migration timestamp to now + its rank in seconds.
func newStamps(files []string) map[string]string {
	old := []string{}
	for _, f := range files {
		if mm := migrationRe.FindStringSubmatch(f); mm != nil {
			old = append(old, mm[2])
		}
	}
	sort.Strings(old)
	out := map[string]string{}
	now := time.Now().UTC()
	for i, ts := range old {
		if _, ok := out[ts]; !ok {
			out[ts] = now.Add(time.Duration(i) * time.Second).Format("20060102150405")
		}
	}
	return out
}

var corsPlugRe = regexp.MustCompile(`\{:cors_plug,\s*"[^"]*"\},`)

// mixDependency ports add_auth_mix_dependency, fetching deps from the tool cache.
func mixDependency(a api.ApiAppData) error {
	file := filepath.Join(a.AppDir, a.Name()+"/mix.exs")
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	content := restoreBasePackages(a, string(raw))
	// The cached auth app's mix.exs already has these deps; the web and core edits still apply
	if !strings.Contains(content, "{:pbkdf2_elixir") {
		if !corsPlugRe.MatchString(content) {
			return fmt.Errorf("failed to locate cors_plug dependency block while adding pbkdf2_elixir")
		}
		if err := writeAuthDeps(file, content); err != nil {
			return err
		}
	}
	return webAndCoreDeps(a)
}

const (
	credoDep      = "{:credo, \"~> 1.7\", only: [:dev, :test], runtime: false},\n      "
	ithibatiAlias = "\n      \"ithibati.check\": [\"compile\", \"ithibati.doctor\", \"credo --checks Ithibati\"],"
)

// writeAuthDeps adds the auth deps and the ithibati.check alias. A cached mix.exs kept credo (an
// only: dep stays in the app) and the alias through the bundler's run, so those are not added twice.
func writeAuthDeps(file, content string) error {
	credo, alias := credoDep, ithibatiAlias
	if strings.Contains(content, "{:credo,") {
		credo = ""
	}
	if strings.Contains(content, "\"ithibati.check\":") {
		alias = ""
	}
	content = corsPlugRe.ReplaceAllLiteralString(content, "{:pbkdf2_elixir, \"~> 3.0\"},\n      {:ithibati, \"~> 0.11\"},\n      {:nimble_totp, \"~> 1.0\"},\n      "+credo+"{:cors_plug, \"~> 3.0\"},")
	content = strings.Replace(content, "setup: [\"deps.get\"],", "setup: [\"deps.get\"],"+alias, 1)
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		return err
	}
	fsgen.Track(file, "add_auth_mix_dependency")
	return nil
}

func webAndCoreDeps(a api.ApiAppData) error {
	webMix := filepath.Join(a.WebDir, "mix.exs")
	if raw, err := os.ReadFile(webMix); err == nil && !strings.Contains(string(raw), ":phoenix_test_playwright") {
		// ithibati too, without only: (imm_dep_manager declares it for every env): the passkey browser test imports Ithibati.Testing.Passkeys
		web := rep(string(raw), `(defp deps do\s*\n\s*\[)`, "", "$1\n      {:phoenix_test_playwright, \"~> 0.19.0\", only: :test, runtime: false},\n      {:ithibati, \"~> 0.11\"},\n      {:websockex, \"~> 0.4\", only: :test},")
		_ = os.WriteFile(webMix, []byte(web), 0o644)
		fsgen.Track(webMix, "add_auth_mix_dependency")
	}
	coreMix := filepath.Join(a.LibDir, "mix.exs")
	if raw, err := os.ReadFile(coreMix); err == nil && !strings.Contains(string(raw), "{:swoosh") {
		core := rep(string(raw), `(defp deps do\s*\[\s*\n)`, "", "$1      {:swoosh, \"~> 1.30\"},\n      {:req, \"~> 0.7\"},\n")
		_ = os.WriteFile(coreMix, []byte(core), 0o644)
		fsgen.Track(coreMix, "add_auth_mix_dependency")
	}
	return knowngood.MixDepsGet(a.UmbrellaDir, "add_auth_mix_dependency", false)
}

// AddDb is composite/add_db's port, set by the add_db package: add_auth gives the auth API its own
// database (<app>_auth_db holding <App>.AuthRepo). Nil skips the injections add_db makes into
// existing files; its new files still come from the cached add_auth output.
var AddDb func(a api.ApiAppData, name string, usedBy []string) error

// PackagesToDepManager is injectors/release inject_packages_to_dep_manager's port, set by the
// release package. Nil leaves the auth packages in each app's mix.exs.
var PackagesToDepManager func(a api.ApiAppData) error

// SyncGraphqlAuth is injectors/add_graphql sync_graphql_auth's port, set by the add_graphql package:
// a project that already has a GraphQL server gets its auth wiring once the auth system exists.
// Nil skips it.
var SyncGraphqlAuth func(a api.ApiAppData) error

// HasAuthApp: the auth app exists once add_auth has ever run.
func HasAuthApp(a appdata.AppData) bool { return appdata.HasAuthApp(a) }

// HasAuthSystem: the auth app and the shared UserMenu exist only once add_auth has run.
func HasAuthSystem(a api.ApiAppData) bool {
	return exists(filepath.Join(a.AppDir, a.Name())) && authui.HasAuthUI(a.AppData)
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// addAuthModules: the auth API app, its database and the backend and frontend auth modules.
func addAuthModules(a api.ApiAppData) error {
	logx.Log(2, "BLUE", "\nGenerating base API for "+a.Name()+"...")
	if err := writeFiles(a); err != nil {
		return err
	}
	if err := api.Inject(a); err != nil {
		return err
	}
	// add_api's release step, after its config injectors write config.exs: the auth app is a
	// component, in the README's apps and the compose files
	if _, err := components.InjectComponentToConfig(a.AppData, a.ApiNameSnake, a.Name(), ""); err != nil {
		return err
	}
	if err := initdocker.SyncDocker(a.AppData); err != nil {
		return err
	}
	if AddDb != nil {
		if err := AddDb(a, "auth", []string{filepath.Join(a.AppDir, a.Name())}); err != nil {
			return err
		}
	}
	logx.Log(2, "BLUE", "\nAdding authentication modules...")
	return nil
}

// addAuthConfig: auth deps and config, email, the access plug, API tokens and packages.
func addAuthConfig(a api.ApiAppData) error {
	logx.Log(2, "BLUE", "\nApplying authentication configuration updates...")
	// Several of these edit the same config files, so they run in order
	steps := []func() error{
		func() error { return mixDependency(a) },
		func() error { _, err := testConfig(a); return err },
		func() error { return configRoot(a) },
		func() error { _, err := dockerConfig(a); return err },
		func() error { _, err := customCompiler(a); return err },
		func() error { _, err := runtimeApiToken(a); return err },
		func() error { return noticeMailer(a) },
		func() error { logx.Log(2, "BLUE", "\nAdding email (Swoosh, Mailpit in dev)..."); return nil },
		func() error { _, err := runtimeEmail(a); return err },
		func() error { return envEmail(a) },
		func() error { return require2fa(a) },
		func() error { return accountsConfig(a.AppData) },
		func() error { _, err := assetStreamConfig(a); return err },
		func() error { return securityRuntime(a.AppData) },
		func() error {
			logx.Log(2, "BLUE", "\nRequiring auth tokens for the web API and sockets...")
			return nil
		},
		func() error { return AppsAuth(a.AppData) },
		func() error { logx.Log(2, "GREEN", "\nAuth enhancements applied successfully."); return nil },
		func() error {
			if PackagesToDepManager == nil {
				return nil
			}
			return PackagesToDepManager(a)
		},
		func() error { logx.Log(2, "BLUE", "\nAdding sign in to Swagger UI..."); return swaggerAuth(a) },
		func() error {
			if SyncGraphqlAuth == nil {
				return nil
			}
			return SyncGraphqlAuth(a)
		},
	}
	for _, s := range steps {
		if err := s(); err != nil {
			return err
		}
	}
	return nil
}

// uisWithoutAuth: UIs already signed in are left alone with a warning.
func uisWithoutAuth(uiDirs []string) []string {
	out := []string{}
	for _, d := range uiDirs {
		if authui.UiHasAuth(d) {
			logx.Log(1, "YELLOW", "\nWarning: "+d+" already has auth; leaving it unchanged.")
			continue
		}
		out = append(out, d)
	}
	return out
}

// AddAuth ports composite/add_auth: idempotent, it generates the auth system once, then wires sign in
// into uiDirs (nil: every UI and mobile app) that lack it.
func AddAuth(a api.ApiAppData, uiDirs []string) error {
	if uiDirs == nil {
		uiDirs = append(append([]string{}, a.UiDirs...), a.MobileDirs...)
	}
	generated := HasAuthSystem(a)
	if generated {
		logx.Log(1, "YELLOW", "\nAuth system already generated; skipping shared frontend and backend code.")
	}
	install := installUI(a, generated)
	if !generated {
		if err := addAuthModules(a); err != nil {
			return errors.Join(err, install())
		}
		if err := addAuthConfig(a); err != nil {
			return errors.Join(err, install())
		}
	}
	targets := uisWithoutAuth(uiDirs)
	if len(targets) > 0 {
		logx.Log(2, "BLUE", fmt.Sprintf("\nAdding sign in to %d UI(s)...", len(targets)))
	}
	for _, ui := range targets {
		if err := authui.AddToUI(ui, a.AppData, a.ApiPort); err != nil {
			return errors.Join(err, install())
		}
	}
	// swagger.update's compile skips the UI build (IMM_RELEASE_SHAKE), so it never touches node_modules
	if !generated {
		swaggerUpdate(a)
	}
	return install()
}

// installUI writes the auth UI packages into apps/package.json and starts their offline install in
// the background, so linking antd's ~4,500 files (9 s on Windows) overlaps the rest of -add_auth.
// Nothing after it edits package.json. The returned func waits for it. TS installs before its
// config injectors format; here a format that fails while packages are relinked runs again after. With the auth system already
// generated, the deps are there, and the install just runs at the end.
func installUI(a api.ApiAppData, generated bool) func() error {
	pnpm := func() error {
		return knowngood.PnpmInstall(a.AppDir, home.PnpmInstall(), run.Opts{Quiet: true, Caller: "add_auth"})
	}
	if generated {
		return pnpm
	}
	if err := uiDependencies(a); err != nil {
		return func() error { return err }
	}
	done, linked := make(chan error, 1), make(chan struct{})
	go func() { done <- pnpm(); close(linked) }()
	// The project's format alias runs oxfmt from node_modules, which this install is relinking
	fsgen.WaitFor(func() { <-linked })
	return func() error { err := <-done; fsgen.WaitFor(nil); return err }
}

var depsTopRe = regexp.MustCompile(`(defp deps do\s*\n\s*\[)`)

// restoreBasePackages puts add_api's package deps back into a cached auth mix.exs whose
// packages the bundler's TS run already moved to imm_dep_manager. TS adds the auth deps while
// they're still there (add_api movePackages: false), then moves them all; the Go flow then matches.
func restoreBasePackages(a api.ApiAppData, content string) string {
	if corsPlugRe.MatchString(content) || !strings.Contains(content, "{:imm_dep_manager") {
		return content
	}
	missing := []string{}
	for _, p := range api.BasePackages(a) {
		name := p[:strings.Index(p, ",")]
		if !strings.Contains(content, name+",") {
			missing = append(missing, p)
		}
	}
	if len(missing) == 0 {
		return content
	}
	return depsTopRe.ReplaceAllLiteralString(content, "defp deps do\n    [\n      "+strings.Join(missing, ",\n      ")+",")
}
