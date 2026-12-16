package mobilekit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMergeMovesNewFilesAndKeepsExisting(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	write := func(root, rel, body string) {
		p := filepath.Join(root, rel)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(body), 0o644)
	}
	write(src, "files/aa/new", "new")
	write(src, "files/bb/same", "src")
	write(dest, "files/bb/same", "dest")
	if err := merge(src, dest); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "files/aa/new")); string(b) != "new" {
		t.Fatalf("new file not moved: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "files/bb/same")); string(b) != "dest" {
		t.Fatalf("existing file replaced: %q", b)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatal("src not removed")
	}
}
