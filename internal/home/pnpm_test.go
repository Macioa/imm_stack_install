package home

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The flags every offline install needs (PNPM.md, rule 4).
func TestPnpmInstallFlags(t *testing.T) {
	cmd := PnpmInstall()
	for _, flag := range []string{"--offline", "--config.minimum-release-age=0", "--store-dir", "--cache-dir"} {
		if !strings.Contains(cmd, flag) {
			t.Errorf("PnpmInstall() lost %s: %s", flag, cmd)
		}
	}
}

// No command writes its own pnpm install line; they all go through PnpmInstall (PNPM.md, rule 4).
// The bundler is exempt: its installs run online against the real registry.
func TestNoAdHocPnpmInstall(t *testing.T) {
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if filepath.Base(path) == "home.go" {
			return nil
		}
		if strings.Contains(string(raw), `"pnpm install`) || strings.Contains(string(raw), "`pnpm install") {
			t.Errorf("%s builds its own pnpm install command; use home.PnpmInstall()", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
