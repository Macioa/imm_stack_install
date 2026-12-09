// Package versions reads and writes the version records in versions/ (see CLAUDE.md, "Versions"):
//
//	port_main.json   what the ported ImmutableStack commit pins for the main stack (declared)
//	port_expo.json   what that commit pins for mobile (Expo) apps (declared)
//	bundle_main.json what each OS/arch main bundle actually holds (resolved), one entry per platform
//	bundle_expo.json the same for the mobile bundle (empty until it exists)
//	devkit.json      the dev kit installers, one entry per platform
//
// Go modules are not tracked here: they belong to this repo and live in go.mod like any app.
package versions

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

const Dir = "versions"

const (
	PortMain   = "port_main.json"
	PortExpo   = "port_expo.json"
	BundleMain = "bundle_main.json"
	BundleExpo = "bundle_expo.json"
	Devkit     = "devkit.json"
)

// Port is what one ImmutableStack commit declares: toolchain pins, tools and package requirements.
type Port struct {
	Repo        string            `json:"repo"`
	Branch      string            `json:"branch"`
	Commit      string            `json:"commit"`
	Description string            `json:"description"` // what this record covers, in plain words
	PortedAt    string            `json:"ported_at"`
	Toolchain   map[string]string `json:"toolchain"` // versions.sh, plus PNPM_VERSION (port-only pin)
	Tools       map[string]string `json:"tools"`     // CLI tools the stack installs (agentsync, graphify, oxfmt, ...)
	Hex         map[string]string `json:"hex"`       // requirement as written in the generators
	Npm         map[string]string `json:"npm"`
}

// Bundle is what one built bundle actually holds, resolved from its lockfiles.
type Bundle struct {
	Source    string            `json:"source"` // ImmutableStack commit it was built from
	BuiltAt   string            `json:"built_at"`
	Archive   string            `json:"archive"`
	SHA256    string            `json:"sha256"`
	Toolchain map[string]string `json:"toolchain"`
	Hex       map[string]string `json:"hex"`
	Npm       map[string]string `json:"npm"` // several resolved versions are comma separated
}

// DevkitEntry is one platform's dev kit archive and the installers in it.
type DevkitEntry struct {
	BuiltAt string         `json:"built_at"`
	Archive string         `json:"archive"`
	SHA256  string         `json:"sha256"`
	Size    int64          `json:"size"`
	Apps    map[string]App `json:"apps"`
}

type App struct {
	Name    string `json:"name"`
	File    string `json:"file"`
	Version string `json:"version"`
	Source  string `json:"source"`
	SHA256  string `json:"sha256"`
}

// Platform is the key for per-platform records, e.g. windows_amd64.
func Platform() string { return runtime.GOOS + "_" + runtime.GOARCH }

// Path is versions/<name> under root (the repo root).
func Path(root, name string) string { return filepath.Join(root, Dir, name) }

func Read(root, name string, v any) error {
	raw, err := os.ReadFile(Path(root, name))
	if err != nil {
		return fmt.Errorf("run from the repo root (%s missing): %w", filepath.Join(Dir, name), err)
	}
	return json.Unmarshal(raw, v)
}

func Write(root, name string, v any) error {
	raw, _ := json.MarshalIndent(v, "", "  ")
	_ = os.MkdirAll(filepath.Join(root, Dir), 0o755)
	return os.WriteFile(Path(root, name), append(raw, '\n'), 0o644)
}

func ReadPort(root, name string) (Port, error) {
	var p Port
	return p, Read(root, name, &p)
}

// Source is the repo/branch/commit map the bundler and snapshot manifest use.
func (p Port) Source() map[string]string {
	return map[string]string{"repo": p.Repo, "branch": p.Branch, "commit": p.Commit}
}

// SetEntry replaces one platform's entry in a per-platform record (bundle_*.json, devkit.json).
func SetEntry[T any](root, name, platform string, entry T) error {
	all := map[string]T{}
	if _, err := os.Stat(Path(root, name)); err == nil {
		if err := Read(root, name, &all); err != nil {
			return err
		}
	}
	all[platform] = entry
	return Write(root, name, all)
}
