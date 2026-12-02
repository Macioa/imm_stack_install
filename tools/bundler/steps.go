package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

const sentinel = "zqx_sentinel"

// readPortSource parses KEY=VALUE lines (repo, branch, commit).
func readPortSource(file string) (map[string]string, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, fmt.Errorf("run from the repo root (PORT_SOURCE missing): %w", err)
	}
	defer f.Close()
	out := map[string]string{}
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if k, v, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") {
			out[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
	}
	return out, nil
}

var versionLine = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)=(.*)$`)

func readVersions(file string) (map[string]string, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		if m := versionLine.FindStringSubmatch(strings.TrimRight(line, "\r")); m != nil {
			out[m[1]] = strings.Trim(m[2], `"' `)
		}
	}
	if pnpm, _ := readPortSource("PORT_SOURCE"); pnpm["pnpm_version"] != "" {
		out["PNPM_VERSION"] = pnpm["pnpm_version"]
	}
	return out, nil
}

func checkout(source map[string]string, dir string) (string, error) {
	step("cloning " + source["repo"] + " @ " + source["commit"])
	if err := sh(filepath.Dir(dir), nil,
		fmt.Sprintf("git clone --branch %s %s %s", source["branch"], source["repo"], filepath.ToSlash(dir)),
	); err != nil {
		return "", err
	}
	return dir, sh(dir, nil, "git checkout --detach "+source["commit"])
}

// toolchain installs pinned Erlang, Elixir and Node with mise into a private data dir and
// copies them into the bundle; pnpm and agentsync install with the bundled npm.
func toolchain(v map[string]string, d dirsT) error {
	data := filepath.Join(filepath.Dir(d.root), "mise")
	env := []string{"MISE_DATA_DIR=" + data, "MISE_YES=1"}
	tools := map[string]string{
		"erlang": v["ERLANG_VERSION"],
		"elixir": v["ELIXIR_VERSION"],
		"node":   v["NODE_VERSION"],
	}
	for tool, ver := range tools {
		if err := sh(".", env, fmt.Sprintf("mise install %s@%s", tool, ver)); err != nil {
			return err
		}
		where, err := shOut(".", env, fmt.Sprintf("mise where %s@%s", tool, ver))
		if err != nil {
			return err
		}
		if err := copyTree(where, filepath.Join(d.toolchain, tool)); err != nil {
			return err
		}
	}
	tenv := toolEnv(d)
	pnpm := v["PNPM_VERSION"]
	if pnpm == "" {
		pnpm = "latest"
	}
	return sh(d.toolchain, tenv,
		fmt.Sprintf(`npm install --prefix "%s" pnpm@%s`, filepath.ToSlash(filepath.Join(d.toolchain, "pnpm_pkg")), pnpm),
		fmt.Sprintf(`npm install --prefix "%s" @dallay/agentsync@%s`, filepath.ToSlash(filepath.Join(d.toolchain, "agentsync")), v["AGENTSYNC_VERSION"]),
		linkPnpm(d),
		`mix local.hex --force`, `mix local.rebar --force`,
	)
}

// linkPnpm exposes the npm-installed pnpm shims as toolchain/pnpm on PATH.
func linkPnpm(d dirsT) string {
	bin := filepath.ToSlash(filepath.Join(d.toolchain, "pnpm_pkg", "node_modules", ".bin"))
	dest := filepath.ToSlash(filepath.Join(d.toolchain, "pnpm"))
	return fmt.Sprintf(`mkdir -p "%s" && cp -r "%s"/* "%s"/`, dest, bin, dest)
}

// tsInit runs the real init with the sentinel name, answering the git prompt with nothing.
func tsInit(src, dir, variant string, env []string) error {
	_ = os.MkdirAll(dir, 0o755)
	flag := map[string]string{"sqlite": " -sqlite"}[variant]
	initJS := filepath.ToSlash(filepath.Join(src, ".build", "init_proj.js"))
	return sh(dir, env, fmt.Sprintf(`printf '\n' | node "%s" %s%s -agents claude`, initJS, sentinel, flag))
}

// preformat formats the init output with the project's own formatters, then checks it.
var preformat = []string{
	"mix format",
	"mix format --check-formatted",
	"cd apps && ./node_modules/.bin/oxfmt . && ./node_modules/.bin/oxfmt --check .",
}

// excluded never enters the snapshot: deps come from the tool cache at init time.
var excluded = map[string]bool{"deps": true, "_build": true, "node_modules": true, ".git": true, "graphify-out": true, ".elixir_ls": true}

// snapshot writes base/, overlays/sqlite and collects deps, dep beams and the manifest.
func snapshot(runs string, d dirsT, env []string, source map[string]string) (string, error) {
	pg := filepath.Join(runs, "postgres", sentinel+"_umbrella")
	lite := filepath.Join(runs, "sqlite", sentinel+"_umbrella")
	base := filepath.Join(d.snapshot, "base")
	for _, u := range []string{pg, lite} {
		if err := sh(u, env, "mix deps.get", "MIX_ENV=dev mix deps.compile"); err != nil {
			return "", err
		}
		if err := copyTree(filepath.Join(u, "deps"), d.mixDeps); err != nil {
			return "", err
		}
		// The cached output is preformatted, so -init never formats
		if err := sh(u, env, preformat...); err != nil {
			return "", err
		}
	}
	if err := copyFiltered(pg, base); err != nil {
		return "", err
	}
	if err := overlay(pg, lite, filepath.Join(d.snapshot, "overlays", "sqlite")); err != nil {
		return "", err
	}
	key, err := toolchainKey(env)
	if err != nil {
		return "", err
	}
	for _, u := range []string{pg, lite} {
		if err := copyDepBeams(u, filepath.Join(d.mixBuild, key)); err != nil {
			return "", err
		}
	}
	return key, writeJSON(filepath.Join(d.snapshot, "manifest.json"), map[string]any{
		"sentinel":    sentinel,
		"staging_dir": filepath.Join(runs, "postgres"),
		"source":      source,
		"overlays":    []string{"sqlite"},
		"toolchain":   key,
	})
}

var versionRe = regexp.MustCompile(`Elixir ([\d.]+) \(compiled with Erlang/OTP (\d+)\)`)

// toolchainKey matches utils/dep_cache.ts so beams never mix across toolchains.
func toolchainKey(env []string) (string, error) {
	out, err := shOut(".", env, "elixir --version")
	if err != nil {
		return "", err
	}
	m := versionRe.FindStringSubmatch(out)
	if m == nil {
		return "elixir-unknown", nil
	}
	return "elixir-" + m[1] + "-otp" + m[2], nil
}

// copyDepBeams keeps _build/dev/lib/<dep> for deps only; project app beams are per project.
func copyDepBeams(umbrella, dest string) error {
	apps := map[string]bool{}
	entries, _ := os.ReadDir(filepath.Join(umbrella, "apps"))
	for _, e := range entries {
		apps[e.Name()] = true
	}
	lib := filepath.Join(umbrella, "_build", "dev", "lib")
	libs, _ := os.ReadDir(lib)
	for _, l := range libs {
		if apps[l.Name()] {
			continue
		}
		if err := copyTree(filepath.Join(lib, l.Name()), filepath.Join(dest, "dev", "lib", l.Name())); err != nil {
			return err
		}
	}
	return nil
}

func copyFiltered(src, dest string) error {
	return filepath.WalkDir(src, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() && excluded[e.Name()] {
			return filepath.SkipDir
		}
		if e.Type()&fs.ModeSymlink != 0 {
			return nil // agentsync links are re-made at init time
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dest, rel)
		if e.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target)
	})
}

// overlay stores files that differ in variant (and deleted paths) relative to base.
func overlay(base, variant, dest string) error {
	files := filepath.Join(dest, "files")
	seen := map[string]bool{}
	err := filepath.WalkDir(variant, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() && excluded[e.Name()] {
			return filepath.SkipDir
		}
		if e.IsDir() || e.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		rel, _ := filepath.Rel(variant, path)
		seen[filepath.ToSlash(rel)] = true
		if same(path, filepath.Join(base, rel)) {
			return nil
		}
		return copyFile(path, filepath.Join(files, rel))
	})
	if err != nil {
		return err
	}
	deleted := []string{}
	_ = filepath.WalkDir(base, func(path string, e fs.DirEntry, err error) error {
		if e.IsDir() && excluded[e.Name()] {
			return filepath.SkipDir
		}
		rel, _ := filepath.Rel(base, path)
		if !e.IsDir() && e.Type()&fs.ModeSymlink == 0 && !seen[filepath.ToSlash(rel)] {
			deleted = append(deleted, filepath.ToSlash(rel))
		}
		return nil
	})
	_ = os.MkdirAll(dest, 0o755)
	return os.WriteFile(filepath.Join(dest, "deleted.txt"), []byte(strings.Join(deleted, "\n")), 0o644)
}

func same(a, b string) bool {
	x, err1 := os.ReadFile(a)
	y, err2 := os.ReadFile(b)
	return err1 == nil && err2 == nil && bytes.Equal(x, y)
}

func copyTree(src, dest string) error {
	return filepath.WalkDir(src, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dest, rel)
		switch {
		case e.IsDir():
			return os.MkdirAll(target, 0o755)
		case e.Type()&fs.ModeSymlink != 0:
			link, _ := os.Readlink(path)
			_ = os.Remove(target)
			return os.Symlink(link, target)
		default:
			return copyFile(path, target)
		}
	})
}

func copyFile(src, dest string) error {
	_ = os.MkdirAll(filepath.Dir(dest), 0o755)
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, _ := in.Stat()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm()|0o200)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func writeJSON(file string, v any) error {
	raw, _ := json.MarshalIndent(v, "", "  ")
	_ = os.MkdirAll(filepath.Dir(file), 0o755)
	return os.WriteFile(file, raw, 0o644)
}

func writeBundleManifest(root string, source, versions map[string]string, key string) error {
	return writeJSON(filepath.Join(root, "bundle.json"), map[string]any{
		"os": runtime.GOOS, "arch": runtime.GOARCH,
		"source": source, "versions": versions, "toolchain": key,
	})
}

// pack streams staging into a tar.gz and writes its sha256 alongside.
func pack(staging, out string) error {
	_ = os.MkdirAll(out, 0o755)
	name := fmt.Sprintf("imm_stack_bundle_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	file := filepath.Join(out, name)
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	hash := sha256.New()
	gz, _ := gzip.NewWriterLevel(io.MultiWriter(f, hash), gzip.BestCompression)
	tw := tar.NewWriter(gz)
	err = filepath.WalkDir(staging, func(path string, e fs.DirEntry, err error) error {
		if err != nil || path == staging {
			return err
		}
		rel, _ := filepath.Rel(staging, path)
		info, _ := e.Info()
		link := ""
		if e.Type()&fs.ModeSymlink != 0 {
			link, _ = os.Readlink(path)
		}
		h, err := tar.FileInfoHeader(info, link)
		if err != nil {
			return err
		}
		h.Name = filepath.ToSlash(rel)
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		if !e.Type().IsRegular() {
			return nil
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = io.Copy(tw, in)
		return err
	})
	if err != nil {
		return err
	}
	tw.Close()
	gz.Close()
	f.Close()
	sum := hex.EncodeToString(hash.Sum(nil))
	fmt.Println("wrote " + file + "\nsha256 " + sum)
	return os.WriteFile(file+".sha256", []byte(sum+"  "+name+"\n"), 0o644)
}
