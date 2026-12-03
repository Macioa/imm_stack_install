package auth

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Macioa/imm_stack_install/internal/authui"
	"github.com/Macioa/imm_stack_install/internal/cmdutil"
	"github.com/Macioa/imm_stack_install/internal/fsgen"
	"github.com/Macioa/imm_stack_install/internal/gen/api"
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
	stamps := newStamps(files)
	steps := []cmdutil.Step{}
	for _, f := range files {
		if strings.Contains(f, "/src/test/fakeAuthServer.tsx") {
			continue
		}
		rel := r.Replace(f)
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
	content := string(raw)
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

func writeAuthDeps(file, content string) error {
	content = corsPlugRe.ReplaceAllLiteralString(content, "{:pbkdf2_elixir, \"~> 3.0\"},\n      {:ithibati, \"~> 0.11\"},\n      {:nimble_totp, \"~> 1.0\"},\n      {:credo, \"~> 1.7\", only: [:dev, :test], runtime: false},\n      {:cors_plug, \"~> 3.0\"},")
	content = strings.Replace(content, "setup: [\"deps.get\"],", "setup: [\"deps.get\"],\n      \"ithibati.check\": [\"compile\", \"ithibati.doctor\", \"credo --checks Ithibati\"],", 1)
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		return err
	}
	fsgen.Track(file, "add_auth_mix_dependency")
	return nil
}

func webAndCoreDeps(a api.ApiAppData) error {
	webMix := filepath.Join(a.WebDir, "mix.exs")
	if raw, err := os.ReadFile(webMix); err == nil && !strings.Contains(string(raw), ":phoenix_test_playwright") {
		web := rep(string(raw), `(\{:bandit, "[^"]*"\})\n`, "", "$1,\n      {:phoenix_test_playwright, \"~> 0.19.0\", only: :test, runtime: false},\n      {:websockex, \"~> 0.4\", only: :test}\n")
		_ = os.WriteFile(webMix, []byte(web), 0o644)
		fsgen.Track(webMix, "add_auth_mix_dependency")
	}
	coreMix := filepath.Join(a.LibDir, "mix.exs")
	if raw, err := os.ReadFile(coreMix); err == nil && !strings.Contains(string(raw), "{:swoosh") {
		core := rep(string(raw), `(defp deps do\s*\[\s*\n)`, "", "$1      {:swoosh, \"~> 1.30\"},\n      {:req, \"~> 0.7\"},\n")
		_ = os.WriteFile(coreMix, []byte(core), 0o644)
		fsgen.Track(coreMix, "add_auth_mix_dependency")
	}
	_, err := run.Shell(a.UmbrellaDir, "mix deps.get", run.Opts{Caller: "add_auth_mix_dependency"})
	return err
}

// AddAuth ports composite/add_auth.
func AddAuth(a api.ApiAppData) error {
	logx.Log(2, "BLUE", "\nGenerating auth API and modules for "+a.Name()+"...")
	if err := writeFiles(a); err != nil {
		return err
	}
	if err := api.Inject(a); err != nil {
		return err
	}
	logx.Log(2, "BLUE", "\nApplying authentication configuration updates...")
	if err := uiDependencies(a); err != nil {
		return err
	}
	if err := mixDependency(a); err != nil {
		return err
	}
	// Several of these edit the same config files, so they run in order like the TS's awaits
	steps := []func() error{
		func() error { _, err := testConfig(a); return err },
		func() error { _, err := applicationSupervisor(a); return err },
		func() error { return configRoot(a) },
		func() error { _, err := devConfig(a); return err },
		func() error { _, err := dockerConfig(a); return err },
		func() error { _, err := runtimeConfig(a); return err },
		func() error { _, err := dockerCompose(a); return err },
		func() error { _, err := customCompiler(a); return err },
		func() error { _, err := runtimeKeys(a); return err },
		func() error { _, err := runtimeEmail(a); return err },
		func() error { return envEmail(a) },
		func() error { _, err := composeMailpit(a); return err },
		func() error { return require2fa(a) },
		func() error { return webApiAuth(a) },
	}
	for _, s := range steps {
		if err := s(); err != nil {
			return err
		}
	}
	logx.Log(2, "BLUE", "\nAdding sign in to every UI...")
	for _, ui := range a.UiDirs {
		if err := authui.AddToUI(ui, a.AppData); err != nil {
			return err
		}
	}
	_, err := run.Shell(a.AppDir, home.PnpmInstall(), run.Opts{Caller: "add_auth"})
	return err
}
