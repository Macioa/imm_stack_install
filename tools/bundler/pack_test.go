package main

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPackRoundsModTimesDown(t *testing.T) {
	staging, out := t.TempDir(), t.TempDir()
	file := filepath.Join(staging, "stored")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	second := time.Date(2026, 12, 16, 2, 12, 39, 0, time.UTC)
	late := second.Add(800 * time.Millisecond)
	if err := os.Chtimes(file, late, late); err != nil {
		t.Fatal(err)
	}
	if err := pack(staging, out, "b.tar.gz"); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join(out, "b.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	h, err := tar.NewReader(gz).Next()
	if err != nil {
		t.Fatal(err)
	}
	if !h.ModTime.Equal(second) {
		t.Errorf("packed %s, want %s", h.ModTime.UTC(), second)
	}
}
