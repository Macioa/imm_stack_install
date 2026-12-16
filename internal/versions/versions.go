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
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

const Dir = "versions"

const (
	PortMain   = "port_main.json"
	PortExpo   = "port_expo.json"
	BundleMain = "bundle_main.json"
	BundleExpo = "bundle_expo.json"
	Devkit     = "devkit.json"
)

// Every record keeps what identifies it in a "meta" node and its versions beside it. Per-platform
// records (bundle_*.json, devkit.json) have a file meta (description) and a meta per platform.

// PortMeta identifies the ImmutableStack commit a port record describes.
type PortMeta struct {
	Repo        string `json:"repo"`
	Branch      string `json:"branch"`
	Commit      string `json:"commit"`
	Description string `json:"description"` // what this record covers, in plain words
	PortedAt    string `json:"ported_at"`
}

// Port is what one ImmutableStack commit declares: toolchain pins, tools and package requirements.
type Port struct {
	Meta      PortMeta          `json:"meta"`
	Toolchain map[string]string `json:"toolchain"` // versions.sh, plus PNPM_VERSION (port-only pin)
	Tools     map[string]string `json:"tools"`     // CLI tools the stack installs (agentsync, graphify, oxfmt, ...)
	Hex       map[string]string `json:"hex"`       // requirement as written in the generators
	Npm       map[string]string `json:"npm"`
}

// FileMeta describes a per-platform record as a whole. Each platform is built by its own run, so
// LastRun holds one date per platform (the counterpart of a port record's ported_at).
type FileMeta struct {
	Description string            `json:"description"`
	LastRun     map[string]string `json:"last_run"` // platform -> RFC 3339 time of its last run
}

// Platforms is a per-platform record: a file meta and one entry per OS/arch.
type Platforms[T any] struct {
	Meta      FileMeta     `json:"meta"`
	Platforms map[string]T `json:"platforms"`
}

// BundleMeta identifies one built bundle archive.
type BundleMeta struct {
	Source  string `json:"source"` // ImmutableStack commit it was built from
	BuiltAt string `json:"built_at"`
	Archive string `json:"archive"`
	SHA256  string `json:"sha256"`
}

// Bundle is what one built bundle actually holds, resolved from its lockfiles.
type Bundle struct {
	Meta      BundleMeta        `json:"meta"`
	Toolchain map[string]string `json:"toolchain"`
	Hex       map[string]string `json:"hex"`
	Npm       map[string]string `json:"npm"` // several resolved versions are comma separated
}

// DevkitMeta identifies one platform's dev kit archive.
type DevkitMeta struct {
	BuiltAt string `json:"built_at"`
	Archive string `json:"archive"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
}

// DevkitEntry is one platform's dev kit archive and the installers in it.
type DevkitEntry struct {
	Meta DevkitMeta     `json:"meta"`
	Apps map[string]App `json:"apps"`
}

// Descriptions are the file metas of the per-platform records.
var Descriptions = map[string]string{
	BundleMain: "What each OS/arch main bundle actually holds, resolved from its init runs' mix.lock and pnpm-lock.yaml: the toolchain, every hex package and every npm package.",
	BundleExpo: "What each OS/arch mobile (Expo) bundle actually holds, resolved from its lockfiles. Empty until the mobile bundle is built.",
	Devkit:     "The dev kit: per OS/arch, the archive -devkit downloads and the official installer of each app in it (ImmutableStack scripts/dev_kit.md).",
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

// Write keeps requirement operators readable (~>, >=) instead of json.Marshal's > escapes.
func Write(root, name string, v any) error {
	buf := bytes.Buffer{}
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	_ = os.MkdirAll(filepath.Join(root, Dir), 0o755)
	return os.WriteFile(Path(root, name), buf.Bytes(), 0o644)
}

func ReadPort(root, name string) (Port, error) {
	var p Port
	return p, Read(root, name, &p)
}

// Source is the repo/branch/commit map the bundler and snapshot manifest use.
func (p Port) Source() map[string]string {
	return map[string]string{"repo": p.Meta.Repo, "branch": p.Meta.Branch, "commit": p.Meta.Commit}
}

// SetEntry replaces one platform's entry in a per-platform record (bundle_*.json, devkit.json)
// and refreshes its file meta.
func SetEntry[T any](root, name, platform string, entry T) error {
	all := Platforms[T]{}
	if _, err := os.Stat(Path(root, name)); err == nil {
		if err := Read(root, name, &all); err != nil {
			return err
		}
	}
	if all.Platforms == nil {
		all.Platforms = map[string]T{}
	}
	if all.Meta.LastRun == nil {
		all.Meta.LastRun = map[string]string{}
	}
	all.Meta.Description = Descriptions[name]
	all.Meta.LastRun[platform] = time.Now().UTC().Format(time.RFC3339)
	all.Platforms[platform] = entry
	return Write(root, name, all)
}
