package snapshot

import (
	"os"
	"path/filepath"
	"testing"
)

// CopyTree must give dest its own files: a project's deps/ and _build share nothing with the bundle.
func TestCopyTreeSharesNoFiles(t *testing.T) {
	src, dest := t.TempDir(), filepath.Join(t.TempDir(), "deps")
	_ = os.MkdirAll(filepath.Join(src, "jason", "lib"), 0o755)
	_ = os.WriteFile(filepath.Join(src, "jason", "lib", "jason.ex"), []byte("bundle"), 0o644)
	if err := CopyTree(src, dest); err != nil {
		t.Fatal(err)
	}
	a, _ := os.Stat(filepath.Join(src, "jason", "lib", "jason.ex"))
	b, err := os.Stat(filepath.Join(dest, "jason", "lib", "jason.ex"))
	if err != nil || os.SameFile(a, b) {
		t.Fatalf("dest file missing or shared with src: %v", err)
	}
	_ = os.WriteFile(filepath.Join(dest, "jason", "lib", "jason.ex"), []byte("project"), 0o644)
	if raw, _ := os.ReadFile(filepath.Join(src, "jason", "lib", "jason.ex")); string(raw) != "bundle" {
		t.Fatalf("writing the copy changed the bundle: %q", raw)
	}
}
