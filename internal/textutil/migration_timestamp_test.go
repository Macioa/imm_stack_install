package textutil

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNextMigrationNeverRepeatsAVersion(t *testing.T) {
	dir, now := t.TempDir(), time.Date(2026, 12, 26, 6, 48, 59, 500, time.UTC)
	if got := nextMigration(dir, now); got != "20261226064859" {
		t.Fatalf("empty folder: %s", got)
	}
	for file, want := range map[string]string{
		"20261226064858_before.exs": "20261226064859",
		"20261226064859_same.exs":   "20261226064900",
		"20261226064903_later.exs":  "20261226064904",
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, file), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if got := nextMigration(dir, now); got != want {
			t.Errorf("after %s: got %s, want %s", file, got, want)
		}
	}
}
