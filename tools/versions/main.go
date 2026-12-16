// Command versions writes the version records in versions/ (see CLAUDE.md, "Versions").
//
//	go run ./tools/versions port -src <ImmutableStack checkout> [-ref origin/beta]
//	    port_main.json and port_expo.json from that commit (run on every port)
//	go run ./tools/versions devkit -dir <dev kit out dir>
//	    this platform's devkit.json entry from the archive pack.sh built (run on every dev kit rebuild)
//
// bundle_main.json is written by tools/bundler itself on every bundle build.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/Macioa/imm_stack_install/internal/devkit"
	"github.com/Macioa/imm_stack_install/internal/versions"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: versions port -src <ImmutableStack> [-ref origin/beta] | devkit -dir <out>")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "port":
		err = port(os.Args[2:])
	case "devkit":
		err = devkitCmd(os.Args[2:])
	default:
		err = fmt.Errorf("unknown subcommand %s", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "versions:", err)
		os.Exit(1)
	}
}

func git(src string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", src}, args...)...).Output()
	return strings.TrimSpace(string(out)), err
}

// tree exports ref into a temp dir so the checkout's own branch is never switched.
func tree(src, ref string) (string, func(), error) {
	dir, err := os.MkdirTemp("", "imm_versions")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	archive := exec.Command("git", "-C", src, "archive", ref)
	untar := exec.Command("tar", "-x", "-C", dir)
	pipe, _ := archive.StdoutPipe()
	untar.Stdin = pipe
	if err := untar.Start(); err != nil {
		return "", cleanup, err
	}
	if err := archive.Run(); err != nil {
		return "", cleanup, err
	}
	return dir, cleanup, untar.Wait()
}

var graphifyPkg = regexp.MustCompile(`GRAPHIFY_PACKAGE = "([^"]+)"`)

func isMobile(rel string) bool {
	return strings.Contains(rel, "add_mobile") || strings.Contains(rel, "mobile_")
}

func port(args []string) error {
	fs := flag.NewFlagSet("port", flag.ExitOnError)
	src := fs.String("src", "", "ImmutableStack checkout")
	ref := fs.String("ref", "origin/beta", "commit or ref to record")
	_ = fs.Parse(args)
	if *src == "" {
		return fmt.Errorf("-src is required")
	}
	prev, _ := versions.ReadPort(".", versions.PortMain)
	commit, err := git(*src, "rev-parse", *ref)
	if err != nil {
		return fmt.Errorf("rev-parse %s: %w", *ref, err)
	}
	dir, cleanup, err := tree(*src, commit)
	defer cleanup()
	if err != nil {
		return err
	}
	toolchain, err := versions.ReadVersionsSh(filepath.Join(dir, "scripts", "versions.sh"))
	if err != nil {
		return err
	}
	// pnpm and immgit are port-only pins (not in versions.sh): carried from the last record, edited by hand
	for _, k := range []string{"PNPM_VERSION", "IMMGIT_VERSION"} {
		if prev.Toolchain[k] != "" {
			toolchain[k] = prev.Toolchain[k]
		}
	}
	srcDirs := []string{"commands", "composite", "generators", "injectors", "readers", "utils"}
	hexMain, npmMain, toolsMain := versions.ScanDeclared(dir, srcDirs, func(rel string) bool { return !isMobile(rel) })
	hexExpo, npmExpo, toolsExpo := versions.ScanDeclared(dir, srcDirs, isMobile)
	if raw, err := os.ReadFile(filepath.Join(dir, "composite", "init_graphify", "index.ts")); err == nil {
		if m := graphifyPkg.FindSubmatch(raw); m != nil {
			toolsMain[string(m[1])] = "unpinned (latest at install)"
		}
	}
	base := versions.Port{Meta: versions.PortMeta{Repo: or(prev.Meta.Repo, "https://github.com/Macioa/ImmutableStack.git"),
		Branch: or(prev.Meta.Branch, "beta"), Commit: commit, PortedAt: time.Now().Format("2006-01-02")}}
	mainRec, expoRec := base, base
	mainRec.Meta.Description = "Main stack: the pinned toolchain (Erlang, Elixir, Node, pnpm, AgentSync), the CLI tools init runs, the hex deps of the Phoenix umbrella and the npm deps of its React/Vite UI."
	expoRec.Meta.Description = "Mobile (Expo) apps that -add_mobile adds: the create-expo-app version and template they are scaffolded from, and the npm deps they pin. Kept out of the main bundle."
	mainRec.Toolchain, mainRec.Tools, mainRec.Hex, mainRec.Npm = toolchain, toolsMain, hexMain, npmMain
	expoRec.Toolchain, expoRec.Tools, expoRec.Hex, expoRec.Npm = map[string]string{}, toolsExpo, hexExpo, npmExpo
	if err := versions.Write(".", versions.PortMain, mainRec); err != nil {
		return err
	}
	fmt.Printf("port_main: %s, %d toolchain, %d tools, %d hex, %d npm\n", commit[:7], len(toolchain), len(toolsMain), len(hexMain), len(npmMain))
	fmt.Printf("port_expo: %d tools, %d hex, %d npm\n", len(toolsExpo), len(hexExpo), len(npmExpo))
	return versions.Write(".", versions.PortExpo, expoRec)
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func fileSHA(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), n, err
}

// fileVersion reads an installer's product version (Windows file metadata).
func fileVersion(path string) string {
	if runtime.GOOS != "windows" {
		return "unknown"
	}
	out, err := exec.Command("powershell", "-NoProfile", "-Command",
		"$v=(Get-Item -LiteralPath '"+path+"').VersionInfo; if ($v.ProductVersion) { $v.ProductVersion } else { $v.FileVersion }").Output()
	if v := strings.TrimSpace(string(out)); err == nil && v != "" {
		return v
	}
	return "unknown"
}

// claudeVersion asks the (signature-checked) claude.exe, which carries no file version metadata.
func claudeVersion(path string) string {
	out, err := exec.Command(path, "--version").Output()
	if f := strings.Fields(string(out)); err == nil && len(f) > 0 {
		return f[0]
	}
	return "unknown"
}

func devkitCmd(args []string) error {
	fs := flag.NewFlagSet("devkit", flag.ExitOnError)
	dir := fs.String("dir", "", "the out dir pack.sh wrote (holds the archive and devkit/)")
	_ = fs.Parse(args)
	if *dir == "" {
		return fmt.Errorf("-dir is required")
	}
	archive := filepath.Join(*dir, devkit.ArchiveName())
	sum, size, err := fileSHA(archive)
	if err != nil {
		return err
	}
	entry := versions.DevkitEntry{Apps: map[string]versions.App{},
		Meta: versions.DevkitMeta{BuiltAt: time.Now().UTC().Format(time.RFC3339), Archive: devkit.ArchiveName(), SHA256: sum, Size: size}}
	for _, it := range devkit.Items {
		path := filepath.Join(*dir, "devkit", it.File)
		appSum, _, err := fileSHA(path)
		if err != nil {
			return err
		}
		v := fileVersion(path)
		if v == "unknown" && it.ID == "claude" {
			v = claudeVersion(path)
		}
		entry.Apps[it.ID] = versions.App{Name: it.Name, File: it.File, Version: v, Source: it.Source, SHA256: appSum}
	}
	fmt.Printf("devkit %s: %d apps, %s\n", versions.Platform(), len(entry.Apps), sum[:12])
	return versions.SetEntry(".", versions.Devkit, versions.Platform(), entry)
}
