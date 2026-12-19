package install

import (
	"os"
	"path/filepath"

	"github.com/Macioa/imm_stack_install/internal/home"
	"github.com/Macioa/imm_stack_install/internal/progress"
)

func userMixHome() string {
	if dir := os.Getenv("MIX_HOME"); dir != "" {
		return dir
	}
	dir, _ := os.UserHomeDir()
	return filepath.Join(dir, ".mix")
}

func hasHex(mixHome string) bool {
	found, _ := filepath.Glob(filepath.Join(mixHome, "archives", "hex-*"))
	return len(found) > 0
}

func shareHexWithUserMix() error {
	own := userMixHome()
	if hasHex(own) || !hasHex(home.MixHome()) {
		return nil
	}
	return progress.Step("  adding Hex to "+own, func() error { return copyHex(home.MixHome(), own) })
}

func copyHex(bundled, own string) error {
	archives, _ := filepath.Glob(filepath.Join(bundled, "archives", "hex-*"))
	rebars, _ := filepath.Glob(filepath.Join(bundled, "elixir", "*"))
	for _, src := range append(archives, rebars...) {
		rel, err := filepath.Rel(bundled, src)
		if err != nil {
			return err
		}
		if err := copyDirOnce(src, filepath.Join(own, rel)); err != nil {
			return err
		}
	}
	return nil
}

func copyDirOnce(src, dest string) error {
	if _, err := os.Stat(dest); err == nil {
		return nil
	}
	return os.CopyFS(dest, os.DirFS(src))
}
