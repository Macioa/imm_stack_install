// Package home resolves the tool's own directories, separate from ~/.immutable_dep_cache.
package home

import (
	"os"
	"path/filepath"
	"runtime"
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
func Settings() string  { return filepath.Join(Root(), "settings.json") }
func Manifest() string  { return filepath.Join(Root(), "bundle.json") }
func Downloads() string { return filepath.Join(Root(), "downloads") }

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
		filepath.Join(tc, "pnpm_pkg", "node_modules", ".bin"),
		filepath.Join(tc, "agentsync", "node_modules", ".bin"),
	}
}

// Env returns the process env with the pinned toolchain and tool-only caches applied.
func Env() []string {
	path := append(Bins(), os.Getenv("PATH"))
	return append(os.Environ(),
		"PATH="+joinList(path),
		"HEX_HOME="+HexHome(),
		"MIX_HOME="+MixHome(),
		"HEX_OFFLINE=1",
		"SKIP_UI_INSTALL=1",
		"npm_config_store_dir="+PnpmStore(),
	)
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
