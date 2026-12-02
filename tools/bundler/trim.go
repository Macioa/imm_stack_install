package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// pnpmAsset names pnpm's single-file release for this platform, e.g. pnpm-win32-x64.zip.
func pnpmAsset() string {
	plat := map[string]string{"windows": "win32", "darwin": "darwin", "linux": "linux"}[runtime.GOOS]
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[runtime.GOARCH]
	ext := ".tar.gz"
	if runtime.GOOS == "windows" {
		ext = ".zip"
	}
	return "pnpm-" + plat + "-" + arch + ext
}

// installPnpm puts pnpm's standalone executable in toolchain/pnpm. The npm package ships the
// same ~50 MB binary under several alias names, so it is not used.
func installPnpm(version, dest string) error {
	url := "https://github.com/pnpm/pnpm/releases/download/v" + version + "/" + pnpmAsset()
	fmt.Println("$ download " + url)
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	name := "pnpm"
	if runtime.GOOS == "windows" {
		name = "pnpm.exe"
	}
	bin, err := findInArchive(raw, name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dest, name), bin, 0o755)
}

func findInArchive(raw []byte, name string) ([]byte, error) {
	if zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw))); err == nil {
		for _, f := range zr.File {
			if filepath.Base(f.Name) == name {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				return io.ReadAll(rc)
			}
		}
		return nil, fmt.Errorf("%s not in pnpm archive", name)
	}
	gz, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err != nil {
			return nil, fmt.Errorf("%s not in pnpm archive: %w", name, err)
		}
		if filepath.Base(h.Name) == name && h.Typeflag == tar.TypeReg {
			return io.ReadAll(tr)
		}
	}
}

// pruneErlang drops what projects never use at run or compile time: docs, sources, debug
// symbols and the bundled VC++ redistributable installer. Headers (include/) stay for NIFs.
func pruneErlang(root string) error {
	var freed int64
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		parts := strings.Split(filepath.ToSlash(rel), "/")
		name := e.Name()
		drop := (e.IsDir() && (name == "doc" || name == "examples" || (name == "src" && len(parts) == 3 && parts[0] == "lib"))) ||
			strings.HasSuffix(name, ".pdb") || name == "vc_redist.exe"
		if !drop {
			return nil
		}
		freed += size(path)
		if err := os.RemoveAll(path); err != nil {
			return err
		}
		if e.IsDir() {
			return filepath.SkipDir
		}
		return nil
	})
	fmt.Printf("pruned %d MB from erlang\n", freed>>20)
	return err
}

func size(path string) int64 {
	var total int64
	_ = filepath.WalkDir(path, func(_ string, e fs.DirEntry, _ error) error {
		if info, err := e.Info(); err == nil && !e.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}
