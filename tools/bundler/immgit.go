package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
)

// immgitReleases is where ImmGit publishes one binary per OS/arch (a var so tests can serve it).
var immgitReleases = "https://github.com/Macioa/ImmGit/releases/download"

// immgitAsset is the release asset name for an OS/arch: immgit_<os>_<arch>[.exe].
func immgitAsset(goos, goarch string) string {
	return "immgit_" + goos + "_" + goarch + map[string]string{"windows": ".exe"}[goos]
}

// immgitBin is the installed file name: immgit, or immgit.exe on Windows.
func immgitBin(goos string) string { return "immgit" + map[string]string{"windows": ".exe"}[goos] }

// installImmgit downloads the pinned ImmGit release binary for the host into binDir.
func installImmgit(version, binDir string) error {
	if version == "" {
		return fmt.Errorf("IMMGIT_VERSION missing from versions/port_main.json toolchain")
	}
	src := immgitReleases + "/" + version + "/" + immgitAsset(runtime.GOOS, runtime.GOARCH)
	fmt.Println("$ download " + src)
	resp, err := http.Get(src)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: %s", src, resp.Status)
	}
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(binDir, immgitBin(runtime.GOOS)), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, resp.Body)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}
