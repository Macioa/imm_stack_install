// Package home resolves the tool's own directories, separate from ~/.immutable_dep_cache.
package home

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// Root is the tool home, overridable with IMM_STACK_HOME.
func Root() string {
	if dir := os.Getenv("IMM_STACK_HOME"); dir != "" {
		return dir
	}
	dir, _ := os.UserHomeDir()
	return filepath.Join(dir, ".imm_stack_install")
}

func Toolchain() string { return filepath.Join(Root(), "toolchain") }
func Snapshot() string  { return filepath.Join(Root(), "snapshot") }
func MixDeps() string   { return filepath.Join(Root(), "mix_deps") }
func MixBuild() string  { return filepath.Join(Root(), "mix_build") }
func HexHome() string   { return filepath.Join(Root(), "hex") }
func MixHome() string   { return filepath.Join(Root(), "mix") }
func PnpmStore() string { return filepath.Join(Root(), "pnpm_store") }

// PnpmCache keeps pnpm's metadata cache in the tool home, never the user's global one.
func PnpmCache() string { return filepath.Join(Root(), "pnpm_cache") }

// PnpmInstall is the offline install every command runs against the bundle's store.
//
// pnpm 12 checks each lockfile entry's publish date (minimumReleaseAge, 24h) using full registry
// metadata it can only fetch online, so an offline install fails (ERR_PNPM_NO_OFFLINE_META) or
// reaches the network. The bundle's lockfile already passed that check online when the bundle
// was built, so the offline install from the bundle's store turns it off.
func PnpmInstall() string {
	return `pnpm install --offline --no-frozen-lockfile --config.minimum-release-age=0 --store-dir "` + filepath.ToSlash(PnpmStore()) + `" --cache-dir "` + filepath.ToSlash(PnpmCache()) + `"`
}

// PnpmInstallOnline is PnpmInstall without --offline, for packages the bundle does not carry yet (-add_mobile).
func PnpmInstallOnline() string { return strings.Replace(PnpmInstall(), "--offline ", "", 1) }
func Settings() string          { return filepath.Join(Root(), "settings.json") }
func PrimeLog() string          { return filepath.Join(Root(), "prime.log") }
func Manifest() string          { return filepath.Join(Root(), "bundle.json") }
func Downloads() string         { return filepath.Join(Root(), "downloads") }

// Bins lists toolchain bin dirs that go first on PATH for every command the tool runs.
func Bins() []string {
	tc := Toolchain()
	node := filepath.Join(tc, "node", "bin")
	if runtime.GOOS == "windows" {
		node = filepath.Join(tc, "node")
	}
	return []string{
		filepath.Join(tc, "erlang", "bin"),
		filepath.Join(tc, "elixir", "bin"),
		node,
		filepath.Join(tc, "bin"),
		filepath.Join(tc, "pnpm"),
		filepath.Join(tc, "agentsync", "node_modules", ".bin"),
	}
}

// Env returns the process env with the pinned toolchain and tool-only caches applied.
func Env() []string {
	path := append(Bins(), os.Getenv("PATH"))
	return append(append(os.Environ(),
		"PATH="+joinList(path),
		"HEX_HOME="+HexHome(),
		"MIX_HOME="+MixHome(),
		"HEX_OFFLINE=1",
		"SKIP_UI_INSTALL=1",
		"npm_config_store_dir="+PnpmStore(),
		// pnpm 12 ignores npm_config_store_dir but reads pnpm_config_*. The project's own pnpm calls
		// (mix format's `pnpm exec oxfmt`, mix aliases) must use the tool's store, or pnpm recreates
		// node_modules from scratch on every switch between stores (8-16 s on Windows).
		"pnpm_config_store_dir="+PnpmStore(),
		"pnpm_config_cache_dir="+PnpmCache(),
		"pnpm_config_minimum_release_age=0",
		// pnpm exec (mix format's oxfmt) must not start its own install while the tool runs one
		"pnpm_config_verify_deps_before_run=false",
		// Always the bundled pnpm: never download the version a package.json pins
		"pnpm_config_pm_on_fail=ignore",
	), gitRedirects()...)
}

var originURLRe = regexp.MustCompile(`(?m)^\[remote "origin"\]\s*\n(?:\s*\w+\s*=.*\n)*?\s*url\s*=\s*(\S+)`)

// gitRedirects points each git dependency's URL at its checkout in the bundle (git insteadOf through
// GIT_CONFIG_*), so mix deps.get fetches git deps (imm_queue) from the bundle, never the network.
func gitRedirects() []string {
	dirs, _ := os.ReadDir(MixDeps())
	env := []string{}
	for _, d := range dirs {
		raw, err := os.ReadFile(filepath.Join(MixDeps(), d.Name(), ".git", "config"))
		m := originURLRe.FindSubmatch(raw)
		if err != nil || m == nil {
			continue
		}
		n := strconv.Itoa(len(env) / 2)
		local := filepath.ToSlash(filepath.Join(MixDeps(), d.Name()))
		env = append(env, "GIT_CONFIG_KEY_"+n+"=url."+local+".insteadOf", "GIT_CONFIG_VALUE_"+n+"="+string(m[1]))
	}
	if len(env) == 0 {
		return nil
	}
	return append(env, "GIT_CONFIG_COUNT="+strconv.Itoa(len(env)/2))
}

func joinList(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += string(os.PathListSeparator)
		}
		out += p
	}
	return out
}
