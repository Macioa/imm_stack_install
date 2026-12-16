// Package mobilekit installs the mobile bundle: the pnpm packages -add_mobile uses (Expo, React
// Native and their deps) that the main bundle leaves out. It downloads
// imm_stack_mobile_bundle_<os>_<arch>.tar.gz from the bundles release (rule 8 progress), then
// moves its pnpm_store files into the tool's own store, so -add_mobile installs from disk instead
// of the registry. A bundle already installed and current is not downloaded again (rule 10).
// tools/bundler -mobile builds the archive.
package mobilekit

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"github.com/Macioa/imm_stack_install/internal/home"
	"github.com/Macioa/imm_stack_install/internal/install"
)

func ArchiveName() string {
	return fmt.Sprintf("imm_stack_mobile_bundle_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
}

// Dir keeps only the installed archive's stamp once its store files are merged.
func Dir() string { return filepath.Join(home.Root(), "mobile") }

// Install downloads the mobile bundle (unless current) and merges it into the pnpm store.
func Install() error {
	if !install.Installed() {
		return fmt.Errorf("run imm_stack_install -install first")
	}
	src := install.BaseURL() + "/" + ArchiveName()
	if install.Current(src, Dir()) {
		fmt.Println("  mobile tools already installed and current")
		return nil
	}
	if err := install.Unpack(src, Dir(), "  downloading mobile tools"); err != nil {
		return err
	}
	return merge(filepath.Join(Dir(), "pnpm_store"), home.PnpmStore())
}

// merge moves every file of src into dest (content-addressed: an existing file is the same one),
// then removes src.
func merge(src, dest string) error {
	err := filepath.WalkDir(src, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		to := filepath.Join(dest, rel)
		if _, statErr := os.Stat(to); statErr == nil {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		return os.Rename(path, to)
	})
	if err != nil {
		return err
	}
	return os.RemoveAll(src)
}
