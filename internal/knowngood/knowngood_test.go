package knowngood

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSeedMixLockAddsDeclaredAndRequired(t *testing.T) {
	d := t.TempDir()
	os.MkdirAll(filepath.Join(d, "apps", "core"), 0o755)
	os.WriteFile(filepath.Join(d, "apps", "core", "mix.exs"), []byte(`defp deps do [{:mishka_pay, "~> 0.0.4"}] end`), 0o644)
	added := SeedMixLock(d)
	lock, _ := os.ReadFile(filepath.Join(d, "mix.lock"))
	for _, want := range []string{`"mishka_pay": {:hex, :mishka_pay, "0.0.4"`, `"guarded_struct": {:hex, :guarded_struct, "0.1.11"`} {
		if !strings.Contains(string(lock), want) {
			t.Fatalf("missing %s in %v", want, added)
		}
	}
	if again := SeedMixLock(d); len(again) != 0 {
		t.Fatalf("second seed added %v", again)
	}
}

func TestSeedPnpmLockWritesKnownWhenMissing(t *testing.T) {
	d := t.TempDir()
	if got := SeedPnpmLock(d); len(got) != 1 {
		t.Fatal(got)
	}
	raw, _ := os.ReadFile(filepath.Join(d, "pnpm-lock.yaml"))
	if string(raw) != knownPnpmLock {
		t.Fatal("not the known-good lock")
	}
	if got := SeedPnpmLock(d); len(got) != 0 {
		t.Fatalf("second seed added %d", len(got))
	}
}

func TestNeedsHexDownloadOnlyForPackagesOutsideTheBundle(t *testing.T) {
	missing := "** (Mix) Hex is running in offline mode and the registry entry for package broadway is not cached locally"
	if !needsHexDownload(missing) {
		t.Error("a package outside the bundle must be downloaded")
	}
	if needsHexDownload("** (Mix) Hex dependency resolution failed") {
		t.Error("another failure must not go online")
	}
}
