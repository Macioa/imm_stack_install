// Command bundler builds the install bundle for the host OS/arch:
//
//	go run ./tools/bundler [-src <ImmutableStack checkout>] [-out dist] [-keep]
//	go run ./tools/bundler -mobile [-bin <imm_stack_install>] [-out dist]   (mobile bundle, mobile.go)
//
// Steps (each logs; see UPDATING.md):
//  1. check out ImmutableStack at versions/port_main.json's commit and build its TS tool
//  2. install the pinned toolchain from versions.sh with mise into staging/toolchain
//  3. run the real TS init twice with the sentinel name: postgres (base) and -sqlite (overlay)
//  4. snapshot the base tree, diff the sqlite overlay, collect mix deps, dep beams, pnpm store
//  5. pack staging into dist/imm_stack_bundle_<os>_<arch>.tar.gz with a .sha256
//  6. record what it holds in versions/bundle_main.json (this platform's entry)
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/versions"
)

func main() {
	src := flag.String("src", "", "ImmutableStack checkout to use (default: fresh clone of versions/port_main.json)")
	out := flag.String("out", "dist", "output dir for the bundle")
	work := flag.String("work", filepath.Join(os.TempDir(), "imm_stack_bundle"), "scratch dir")
	keep := flag.Bool("keep", false, "keep the scratch dir")
	mobile := flag.Bool("mobile", false, "build the mobile bundle instead (see mobile.go)")
	bin := flag.String("bin", "", "-mobile: the imm_stack_install binary to run (default: built from this checkout)")
	flag.Parse()
	run := func() error { return build(*src, *out, *work, *keep) }
	if *mobile {
		run = func() error { return buildMobile(*bin, *out, filepath.Join(*work, "mobile")) }
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "bundler:", err)
		os.Exit(1)
	}
}

func build(src, out, work string, keep bool) error {
	port, err := versions.ReadPort(".", versions.PortMain)
	if err != nil {
		return err
	}
	source := port.Source()
	// Keep the clone and mise downloads between runs; start staging and init runs fresh
	_ = os.RemoveAll(filepath.Join(work, "staging"))
	_ = os.RemoveAll(filepath.Join(work, "runs"))
	staging := filepath.Join(work, "staging")
	dirs := layout(staging)
	if _, statErr := os.Stat(filepath.Join(work, "src", ".git")); src == "" && statErr == nil {
		src = filepath.Join(work, "src")
		// A kept clone moves to the ported commit; nothing newer is fetched than that commit
		if err := sh(src, nil, "git fetch origin "+source["branch"], "git checkout --detach "+source["commit"]); err != nil {
			return err
		}
	}
	if src == "" {
		if src, err = checkout(source, filepath.Join(work, "src")); err != nil {
			return err
		}
	}
	srcDir = src
	pins, err := readVersions(filepath.Join(src, "scripts", "versions.sh"), port)
	if err != nil {
		return err
	}
	step("building ImmutableStack TS tool")
	if err := sh(src, nil, "npm ci", "npm run build"); err != nil {
		return err
	}
	// The TS tool formats generated files in parallel through `npx oxfmt@<pin>`; concurrent first
	// npx installs of one spec can leave a cache entry without its native binding (seen on Linux).
	// One install up front, with the TS tool's own pin, keeps every later npx a cache hit.
	if err := warmOxfmt(src); err != nil {
		return err
	}
	step("installing toolchain")
	if err := toolchain(pins, dirs); err != nil {
		return err
	}
	env := toolEnv(dirs)
	step("running TS init (postgres, sqlite)")
	runs := filepath.Join(work, "runs")
	for _, variant := range []string{"postgres", "sqlite"} {
		if err := tsInit(src, filepath.Join(runs, variant), variant, env); err != nil {
			return err
		}
	}
	step("snapshotting")
	key, err := snapshot(runs, dirs, env, source)
	if err != nil {
		return err
	}
	if err := writeBundleManifest(dirs.root, source, pins, key); err != nil {
		return err
	}
	// Resolution metadata (abbreviated, not metadata-full) for every package the TS runs installed:
	// post-init commands add UI deps, so the offline install must re-resolve (PNPM.md rule 7)
	if err := copyTree(filepath.Join(work, "pnpm_cache", "v12", "metadata"), filepath.Join(staging, "pnpm_cache", "v12", "metadata")); err != nil {
		return err
	}
	step("packing")
	if err := pack(staging, out, fmt.Sprintf("imm_stack_bundle_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)); err != nil {
		return err
	}
	step("recording versions/" + versions.BundleMain)
	if err := recordBundle(runs, out, source["commit"], pins); err != nil {
		return err
	}
	if !keep {
		_ = os.RemoveAll(work)
	}
	return nil
}

type dirsT struct{ root, toolchain, snapshot, mixDeps, mixBuild, hex, mix, pnpm string }

func layout(root string) dirsT {
	j := func(p string) string { return filepath.Join(root, p) }
	d := dirsT{root, j("toolchain"), j("snapshot"), j("mix_deps"), j("mix_build"), j("hex"), j("mix"), j("pnpm_store")}
	for _, p := range []string{d.toolchain, d.snapshot, d.mixDeps, d.mixBuild, d.hex, d.mix, d.pnpm} {
		_ = os.MkdirAll(p, 0o755)
	}
	return d
}

func toolEnv(d dirsT) []string {
	node := filepath.Join(d.toolchain, "node", "bin")
	if runtime.GOOS == "windows" {
		node = filepath.Join(d.toolchain, "node")
	}
	path := strings.Join([]string{
		filepath.Join(d.toolchain, "erlang", "bin"),
		filepath.Join(d.toolchain, "elixir", "bin"),
		node,
		filepath.Join(d.toolchain, "pnpm"),
		filepath.Join(d.toolchain, "agentsync", "node_modules", ".bin"),
		os.Getenv("PATH"),
	}, string(os.PathListSeparator))
	return []string{
		"PATH=" + path,
		"HEX_HOME=" + d.hex,
		"MIX_HOME=" + d.mix,
		"npm_config_store_dir=" + d.pnpm,
		// The TS tool pins versions through mise shims; the toolchain dirs above already are those versions
		"MISE_ERLANG_VERSION=", "MISE_ELIXIR_VERSION=", "MISE_NODE_VERSION=",
		// pnpm treats any CI (CI=true, or GITHUB_ACTIONS with CI unset) as frozen-lockfile; the TS runs
		// change package.json between installs and seed pnpm-lock.yaml from known_good. CI=false opts out.
		"CI=false",
		// The bundled pnpm only: never download the version a package.json pins
		"pnpm_config_pm_on_fail=ignore",
	}
}

func step(msg string) { fmt.Println("\n==> " + msg) }

// sh runs commands through bash (Git Bash on Windows), like the TS tool.
func sh(dir string, env []string, cmds ...string) error {
	for _, c := range cmds {
		fmt.Println("$ " + c)
		cmd := exec.Command(bash(), "-c", c)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), env...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s: %w", c, err)
		}
	}
	return nil
}

func shOut(dir string, env []string, c string) (string, error) {
	cmd := exec.Command(bash(), "-c", c)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func bash() string {
	if runtime.GOOS != "windows" {
		return "bash"
	}
	for _, p := range []string{os.Getenv("ProgramW6432") + `\Git\bin\bash.exe`, os.Getenv("ProgramFiles") + `\Git\bin\bash.exe`} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "bash"
}

var oxfmtPinRe = regexp.MustCompile(`OXFMT = "(oxfmt@([^"]+))"`)

func warmOxfmt(src string) error {
	raw, err := os.ReadFile(filepath.Join(src, "utils", "format.ts"))
	if err != nil {
		return err
	}
	m := oxfmtPinRe.FindStringSubmatch(string(raw))
	if m == nil {
		fmt.Println("oxfmt pin not found in utils/format.ts; skipping the npx warm-up")
		return nil
	}
	// The pin and the caret range the generated apps/package.json uses
	return sh(os.TempDir(), nil, "npx --yes "+m[1]+" --version", `npx --yes "oxfmt@^`+m[2]+`" --version`)
}
