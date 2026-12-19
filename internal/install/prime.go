package install

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Macioa/imm_stack_install/internal/home"
	"github.com/Macioa/imm_stack_install/internal/run"
)

// Prime runs one throwaway offline pnpm install of the cached init project's UI workspace, so
// the first -init costs what later ones do. On a fresh install pnpm's first run pays two
// one-time costs (see PNPM.md): the first open of every newly written store file, and its
// lockfile supply-chain check, whose result it caches. Both move here, into -install.
func Prime(note func(string)) error {
	log, err := os.Create(home.PrimeLog())
	if err != nil {
		return err
	}
	defer log.Close()
	install := pnpmPrimer(io.MultiWriter(log, &packageCount{note: note}), time.Now().Add(primeLimit))
	base := filepath.Join(home.Snapshot(), "base", "apps")
	dir := filepath.Join(home.Root(), "prime")
	_ = os.RemoveAll(dir)
	defer os.RemoveAll(dir)
	if err := copyManifests(base, dir); err != nil {
		return err
	}
	if err := install(dir, "prime"); err != nil {
		return err
	}
	return primeFull(install)
}

const primeLimit = 10 * time.Minute

type primer func(dir, caller string) error

func pnpmPrimer(output io.Writer, deadline time.Time) primer {
	return func(dir, caller string) error {
		o := run.Opts{Quiet: true, Caller: caller, QuietTee: output, Timeout: max(time.Until(deadline), time.Second)}
		if _, err := run.Shell(dir, home.PnpmInstall()+" --ignore-scripts --reporter=append-only", o); err != nil {
			return fmt.Errorf("%w (log: %s)", err, home.PrimeLog())
		}
		return nil
	}
}

var addedRe = regexp.MustCompile(`added (\d+)`)

type packageCount struct{ note func(string) }

func (c *packageCount) Write(p []byte) (int, error) {
	if found := addedRe.FindAllSubmatch(p, -1); len(found) > 0 {
		c.note(string(found[len(found)-1][1]) + " packages")
	}
	return len(p), nil
}

// primeFull does the same for the UI packages post-init commands add (antd and its ~4,500 files
// from -add_auth): their first import cost 8 s of -add_auth on Windows. The manifests come from
// the sentinel after every post-init command; local file: and link: deps are dropped, and there is
// no lockfile, so it resolves from the shipped metadata.
func primeFull(install primer) error {
	src := filepath.Join(home.Snapshot(), "prime_full")
	if _, err := os.Stat(src); err != nil {
		return nil
	}
	dir := filepath.Join(home.Root(), "prime_full")
	_ = os.RemoveAll(dir)
	defer os.RemoveAll(dir)
	if err := copyManifests(src, dir); err != nil {
		return err
	}
	if err := dropLocalDeps(dir); err != nil {
		return err
	}
	return install(dir, "prime_full")
}

var localDepRe = regexp.MustCompile(`(?m)^\s*"[^"]+":\s*"(file|link):[^"]*",?\r?\n`)

func dropLocalDeps(dir string) error {
	return filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() || e.Name() != "package.json" {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out := localDepRe.ReplaceAllString(string(raw), "")
		// A dropped last entry leaves a trailing comma before }
		out = regexp.MustCompile(`,(\s*\})`).ReplaceAllString(out, "$1")
		return os.WriteFile(path, []byte(out), 0o644)
	})
}

// copyManifests copies the workspace files, the pnpmfile and each package.json: all pnpm needs to install.
func copyManifests(src, dest string) error {
	return filepath.WalkDir(src, func(path string, e os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		depth := len(strings.Split(filepath.ToSlash(rel), "/"))
		if e.IsDir() {
			if depth > 1 && rel != "." {
				return filepath.SkipDir
			}
			return nil
		}
		// .pnpmfile.cjs: the lockfile records its checksum; without it pnpm discards the lockfile and
		// re-resolves, which offline needs metadata-full the bundle does not ship
		keep := map[string]bool{"package.json": true, "pnpm-lock.yaml": true, "pnpm-workspace.yaml": true, ".pnpmfile.cjs": true, ".pnpmfile.mjs": true}
		if !keep[e.Name()] {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		target := filepath.Join(dest, rel)
		_ = os.MkdirAll(filepath.Dir(target), 0o755)
		return os.WriteFile(target, raw, 0o644)
	})
}
