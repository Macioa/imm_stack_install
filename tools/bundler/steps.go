package main

import (
	"archive/tar"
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
	"time"

	"github.com/Macioa/imm_stack_install/internal/versions"
)

const sentinel = "zqx_sentinel"

// readVersions is versions.sh plus the port-only pnpm and immgit pins from port_main.json.
func readVersions(file string, port versions.Port) (map[string]string, error) {
	out, err := versions.ReadVersionsSh(file)
	if err != nil {
		return nil, err
	}
	for _, k := range []string{"PNPM_VERSION", "IMMGIT_VERSION"} {
		if p := port.Toolchain[k]; p != "" {
			out[k] = p
		}
	}
	return out, nil
}

// recordBundle writes this platform's bundle_main.json entry: the resolved hex and npm versions
// of every TS init run (mix.lock, pnpm-lock.yaml), the toolchain pins and the archive checksum.
func recordBundle(runs, out, commit string, pins map[string]string) error {
	name := fmt.Sprintf("imm_stack_bundle_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	sum, _ := os.ReadFile(filepath.Join(out, name+".sha256"))
	entry := versions.Bundle{Meta: versions.BundleMeta{Source: commit, BuiltAt: time.Now().UTC().Format(time.RFC3339), Archive: name},
		Toolchain: pins, Hex: map[string]string{}, Npm: map[string]string{}}
	if f := strings.Fields(string(sum)); len(f) > 0 {
		entry.Meta.SHA256 = f[0]
	}
	for _, variant := range []string{"postgres", "sqlite"} {
		u := filepath.Join(runs, variant, sentinel+"_umbrella")
		entry.Hex = versions.Merge(entry.Hex, versions.MixLock(filepath.Join(u, "mix.lock")))
		entry.Npm = versions.Merge(entry.Npm, versions.PnpmLock(filepath.Join(u, "apps", "pnpm-lock.yaml")))
	}
	if len(entry.Hex) == 0 || len(entry.Npm) == 0 {
		return fmt.Errorf("no resolved versions found under %s (mix.lock or pnpm-lock.yaml moved?)", runs)
	}
	return versions.SetEntry(".", versions.BundleMain, versions.Platform(), entry)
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
// copies them into the bundle; pnpm and agentsync install with the bundled npm, immgit from its release.
func toolchain(v map[string]string, d dirsT) error {
	data := filepath.Join(filepath.Dir(d.root), "mise")
	// MISE_ERLANG_VERSION: mise checks elixir's erlang dependency against the selected erlang,
	// which would otherwise come from whatever config mise finds (a CI image, a user's global one)
	env := []string{"MISE_DATA_DIR=" + data, "MISE_YES=1", "MISE_ERLANG_VERSION=" + v["ERLANG_VERSION"]}
	// In order: elixir's install needs erlang installed first (a map's order is random)
	tools := [][2]string{
		{"erlang", v["ERLANG_VERSION"]},
		{"elixir", v["ELIXIR_VERSION"]},
		{"node", v["NODE_VERSION"]},
	}
	for _, tv := range tools {
		tool, ver := tv[0], tv[1]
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
	if err := pruneErlang(filepath.Join(d.toolchain, "erlang")); err != nil {
		return err
	}
	if err := checkToolchain(d.toolchain); err != nil {
		return err
	}
	tenv := toolEnv(d)
	if err := installImmgit(v["IMMGIT_VERSION"], filepath.Join(d.toolchain, "bin")); err != nil {
		return err
	}
	if err := installPnpm(v["PNPM_VERSION"], filepath.Join(d.toolchain, "pnpm")); err != nil {
		return err
	}
	return sh(d.toolchain, tenv,
		fmt.Sprintf(`npm install --prefix "%s" @dallay/agentsync@%s`, filepath.ToSlash(filepath.Join(d.toolchain, "agentsync")), v["AGENTSYNC_VERSION"]),
		`mix local.hex --force`, `mix local.rebar --force`,
		// TS init no longer installs phx_new itself; its -install (composite/start) does
		fmt.Sprintf(`mix archive.install hex phx_new %s --force`, v["PHOENIX_VERSION"]),
	)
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
		if err := sh(u, env, "mix deps.get", "MIX_ENV=dev mix deps.compile", pnpmToStore(d)); err != nil {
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
	// Post-init commands' new files, captured after the snapshot so it stays the bare init
	for variant, u := range map[string]string{"postgres": pg, "sqlite": lite} {
		if err := genCaches(u, filepath.Join(d.snapshot, "gens", variant), d, env); err != nil {
			return "", err
		}
	}
	// The UI packages post-init commands add (antd from -add_auth, ...), for -install's store priming
	if err := primeManifests(filepath.Join(pg, "apps"), filepath.Join(d.snapshot, "prime_full")); err != nil {
		return "", err
	}
	key, err := toolchainKey(env)
	if err != nil {
		return "", err
	}
	for _, u := range []string{pg, lite} {
		if err := copyTree(filepath.Join(u, "deps"), d.mixDeps); err != nil {
			return "", err
		}
		if err := copyDepBeams(u, filepath.Join(d.mixBuild, key)); err != nil {
			return "", err
		}
	}
	secrets, err := findSecrets(d.snapshot)
	if err != nil {
		return "", err
	}
	return key, writeJSON(filepath.Join(d.snapshot, "manifest.json"), map[string]any{
		"secrets":     secrets,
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
		if excluded[e.Name()] {
			return skip(e)
		}
		if !e.IsDir() && !e.Type().IsRegular() {
			return nil // links and junctions (agentsync, node_modules) are re-made at init time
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
		if excluded[e.Name()] {
			return skip(e)
		}
		if e.IsDir() || !e.Type().IsRegular() {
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
		if excluded[e.Name()] {
			return skip(e)
		}
		rel, _ := filepath.Rel(base, path)
		if e.Type().IsRegular() && !seen[filepath.ToSlash(rel)] {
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
func pack(staging, out, name string) error {
	_ = os.MkdirAll(out, 0o755)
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
		// tar rounds to the nearest second; a time rounded up makes pnpm re-hash the store file
		h.ModTime = h.ModTime.Truncate(time.Second)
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

// secretRe finds per-project secrets: the secret_key_base and signing_salt values phx.new and
// ImmutableStack write, so -init can give each project fresh ones. Only these keys: a looser
// pattern catches ordinary strings like key: "register" in UI code.
var secretRe = regexp.MustCompile(`(?:secret_key_base|signing_salt):\s*"([A-Za-z0-9+/]{8,})"`)

func findSecrets(root string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil || !e.Type().IsRegular() {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil || bytes.IndexByte(raw[:min(len(raw), 8000)], 0) >= 0 {
			return nil
		}
		for _, m := range secretRe.FindAllSubmatch(raw, -1) {
			if v := string(m[1]); !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
		return nil
	})
	return out, err
}

// Sentinels for the values a post-init command takes, so cached output can be renamed.
const (
	sentinelUI       = "zqxuiname"
	sentinelAuthPort = "47913"
)

// genCaches runs each post-init command that writes name-only files on the sentinel project
// and keeps the files it created under snapshot/gens/<command>/files. Edits to existing
// files are Go injectors, so only new files are cached.
func genCaches(umbrella, gensDir string, d dirsT, env []string) error {
	build := filepath.ToSlash(filepath.Join(srcDir, ".build"))
	lib := "apps/" + sentinel + "/lib/typescript/"
	steps := []struct {
		name, cmd string
		// existing files the command regenerates whole (generateFile over them), kept too
		overwrites []string
	}{
		{"add_ui", "node \"" + build + "/add_ui.js\" " + sentinelUI, []string{
			lib + "utils/lorem.ts", lib + "utils/page.ts", lib + "requests/index.tsx", lib + "utils/PhoenixSocketContext.tsx", lib + "components/styles.css",
			lib + "ssr/client.ts", lib + "ssr/render.tsx", lib + "ssr/vite.ts", lib + "ssr/build.ts",
			// gen_home_tsx and gen_theme (generators/gen_react/theme/theme_data.ts THEMES)
			lib + "components/Home.tsx", lib + "components/pager.tsx", lib + "theme/base.css",
			lib + "theme/default.css", lib + "theme/default.ts", lib + "theme/business_slate.css", lib + "theme/business_slate.ts",
			lib + "theme/cozy_clay.css", lib + "theme/cozy_clay.ts", lib + "theme/eink_swiss.css", lib + "theme/eink_swiss.ts",
			lib + "theme/frosted_glass.css", lib + "theme/frosted_glass.ts", lib + "theme/neo_brutalism.css", lib + "theme/neo_brutalism.ts",
			lib + "theme/schoolyard_chalk.css", lib + "theme/schoolyard_chalk.ts",
		}},
		{"add_auth", "node \"" + build + "/add_auth.js\" " + sentinelAuthPort, []string{
			"apps/" + sentinel + "_web/test/test_helper.exs",
		}},
		// Run for their Hex/pnpm packages, so the Go ports' deps.get works offline
		{"add_payments", "node \"" + build + "/add_payments.js\"", nil},
		{"add_queue", "node \"" + build + "/add_queue.js\" zqxqueue", nil},
		{"add_worker", "node \"" + build + "/add_worker.js\" zqxworker -queue zqxqueue", nil},
		{"add_graphql", "node \"" + build + "/add_graphql.js\"", nil},
	}
	if filepath.Base(gensDir) == "postgres" {
		steps = append(steps, struct {
			name, cmd  string
			overwrites []string
		}{"add_db", "node \"" + build + "/add_db.js\" zqxaspects -time_series -vector", nil})
		// An entity with an embedded field, for imm_embed and its Hex packages (Postgres only)
		steps = append(steps, struct {
			name, cmd  string
			overwrites []string
		}{"gen_embedded", "printf '\\n' | node \"" + build + "/genfile.js\" zqxembed && perl -pi -e 's/example3: float;/example3: embedded;/' .genfile_zqxembed.ts && grep -q 'example3: embedded;' .genfile_zqxembed.ts && printf '\\n' | node \"" + build + "/gen.js\" .genfile_zqxembed.ts", nil})
	}
	defer func() {
		// A locked install skips registry metadata, and pnpm also reuses node_modules/.pnpm/lock.yaml.
		// Re-resolving a copy of apps/ without either fetches it for every dependency, so the offline
		// install can re-resolve later package.json edits. The copy sits beside apps/ so ../deps resolves.
		if err := sh(umbrella, env, `rm -rf zzmeta && mkdir zzmeta && tar --exclude=node_modules --exclude=pnpm-lock.yaml --exclude=_build --exclude=deps -cf - -C apps . | tar -xf - -C zzmeta`,
			`cd zzmeta && pnpm install --lockfile-only --config.minimum-release-age=0 --store-dir "`+filepath.ToSlash(d.pnpm)+`" --cache-dir "`+filepath.ToSlash(filepath.Join(filepath.Dir(d.root), "pnpm_cache"))+`"`); err != nil {
			fmt.Println("metadata re-resolution failed:", err)
		}
		_ = os.RemoveAll(filepath.Join(umbrella, "zzmeta"))
	}()
	for _, st := range steps {
		before, err := listFiles(umbrella)
		if err != nil {
			return err
		}
		if err := sh(umbrella, env, st.cmd, pnpmToStore(d), "mix deps.get", "MIX_ENV=dev mix deps.compile"); err != nil {
			return err
		}
		after, err := listFiles(umbrella)
		if err != nil {
			return err
		}
		dest := filepath.Join(gensDir, st.name, "files")
		for _, rel := range st.overwrites {
			after[filepath.FromSlash(rel)] = true
			delete(before, filepath.FromSlash(rel))
		}
		for rel := range after {
			if !before[rel] {
				if err := copyFile(filepath.Join(umbrella, rel), filepath.Join(dest, rel)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func listFiles(root string) (map[string]bool, error) {
	out := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if excluded[e.Name()] {
			return skip(e)
		}
		if e.Type().IsRegular() && !strings.HasPrefix(e.Name(), ".immutable_history") {
			rel, _ := filepath.Rel(root, path)
			out[rel] = true
		}
		return nil
	})
	return out, err
}

// srcDir is the ImmutableStack checkout the bundle is built from (set by build).
var srcDir string

// skip leaves out an excluded entry: a whole dir, or a single link/junction entry
// (SkipDir on a file entry would skip the rest of its parent dir).
func skip(e fs.DirEntry) error {
	if e.IsDir() {
		return filepath.SkipDir
	}
	return nil
}

// pnpmToStore installs the project's UI packages into the bundle's store. The TS tool's own
// pnpm install uses the default store, so the bundle's is filled explicitly. This online install
// runs pnpm's supply-chain checks; the metadata cache it needs stays out of the bundle (see
// home.PnpmInstall).
func pnpmToStore(d dirsT) string {
	return `cd apps && pnpm install --no-frozen-lockfile --store-dir "` + filepath.ToSlash(d.pnpm) + `" --cache-dir "` + filepath.ToSlash(filepath.Join(filepath.Dir(d.root), "pnpm_cache")) + `"`
}

// primeManifests keeps apps/ package.json files (top level and one below) of the sentinel after
// every post-init command ran. -install primes the store with them (install.Prime).
func primeManifests(apps, dest string) error {
	matches, _ := filepath.Glob(filepath.Join(apps, "*", "package.json"))
	matches = append(matches, filepath.Join(apps, "package.json"), filepath.Join(apps, "pnpm-workspace.yaml"))
	for _, m := range matches {
		rel, _ := filepath.Rel(apps, m)
		if strings.Contains(rel, "node_modules") {
			continue
		}
		if err := copyFile(m, filepath.Join(dest, rel)); err != nil {
			return err
		}
	}
	return nil
}

// checkToolchain fails when a staged tool lacks its executables, so a broken mise install (kept by
// -keep, with an emptied bin dir) can never be packed into a bundle.
func checkToolchain(dir string) error {
	ext := map[bool]string{true: ".exe", false: ""}[runtime.GOOS == "windows"]
	bat := map[bool]string{true: ".bat", false: ""}[runtime.GOOS == "windows"]
	node := filepath.Join(dir, "node", "bin", "node")
	if runtime.GOOS == "windows" {
		node = filepath.Join(dir, "node", "node.exe")
	}
	for _, f := range []string{
		filepath.Join(dir, "erlang", "bin", "erl"+ext),
		filepath.Join(dir, "elixir", "bin", "elixir"+bat),
		filepath.Join(dir, "elixir", "bin", "mix"+bat),
		node,
	} {
		if _, err := os.Stat(f); err != nil {
			return fmt.Errorf("toolchain is missing %s (clear the mise installs under the work dir and rebuild): %w", f, err)
		}
	}
	return nil
}
