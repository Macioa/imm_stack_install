package install

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCopyImmgit(t *testing.T) {
	bundleBin, dest := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(bundleBin, immgitName()), []byte("new"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, immgitName()), []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyImmgit(bundleBin, dest); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dest, immgitName()))
	if string(got) != "new" {
		t.Fatalf("immgit = %q, want the bundled copy", got)
	}
	if _, err := os.Stat(filepath.Join(dest, immgitName()+".new")); !os.IsNotExist(err) {
		t.Fatal("temp file left behind")
	}
}

func TestCopyImmgitMissing(t *testing.T) {
	if err := copyImmgit(t.TempDir(), t.TempDir()); err == nil || !strings.Contains(err.Error(), "bundle has no immgit") {
		t.Fatalf("err = %v, want a missing-immgit error", err)
	}
}

// TestCopyImmgitRuns copies a real immgit binary (IMMGIT_BIN) and runs `immgit version` from the copy.
func TestCopyImmgitRuns(t *testing.T) {
	bin := os.Getenv("IMMGIT_BIN")
	if bin == "" {
		t.Skip("set IMMGIT_BIN to a downloaded immgit release binary")
	}
	bundleBin, dest := t.TempDir(), t.TempDir()
	raw, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bundleBin, immgitName()), raw, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyImmgit(bundleBin, dest); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(filepath.Join(dest, immgitName()), "version").CombinedOutput()
	if err != nil {
		t.Fatalf("immgit version: %v\n%s", err, out)
	}
	t.Logf("immgit version: %s", strings.TrimSpace(string(out)))
}
