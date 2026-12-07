package snapshot

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// mix's relative priv symlinks must stay relative symlinks in the project's _build
func TestLinkTreeKeepsRelativeSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows; mix copies there")
	}
	src, dest := t.TempDir(), t.TempDir()
	lib := filepath.Join(src, "dev", "lib", "fs")
	_ = os.MkdirAll(lib, 0o755)
	if err := os.Symlink("../../../../deps/fs/priv", filepath.Join(lib, "priv")); err != nil {
		t.Fatal(err)
	}
	if err := LinkTree(src, dest); err != nil {
		t.Fatal(err)
	}
	got, err := os.Readlink(filepath.Join(dest, "dev", "lib", "fs", "priv"))
	if err != nil || got != "../../../../deps/fs/priv" {
		t.Fatalf("got %q, %v", got, err)
	}
}
