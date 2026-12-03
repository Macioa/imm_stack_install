package install

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Macioa/imm_stack_install/internal/home"
	"github.com/Macioa/imm_stack_install/internal/run"
)

// Prime runs one throwaway offline pnpm install of the cached init project's UI workspace, so
// the first -init costs what later ones do. On a fresh install pnpm's first run pays two
// one-time costs (see PNPM.md): the first open of every newly written store file, and its
// lockfile supply-chain check, whose result it caches. Both move here, into -install.
func Prime() error {
	start := time.Now()
	base := filepath.Join(home.Snapshot(), "base", "apps")
	dir := filepath.Join(home.Root(), "prime")
	_ = os.RemoveAll(dir)
	defer os.RemoveAll(dir)
	if err := copyManifests(base, dir); err != nil {
		return err
	}
	fmt.Print("Priming the package store...")
	_, err := run.Shell(dir, home.PnpmInstall()+" --ignore-scripts", run.Opts{Quiet: true, Caller: "prime"})
	fmt.Printf(" %.1fs\n", time.Since(start).Seconds())
	return err
}

// copyManifests copies the workspace files and each package.json, all pnpm needs to install.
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
		keep := map[string]bool{"package.json": true, "pnpm-lock.yaml": true, "pnpm-workspace.yaml": true}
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
