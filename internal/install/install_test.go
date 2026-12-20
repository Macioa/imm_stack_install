package install

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWriteEntryModTimes(t *testing.T) {
	packed := time.Date(2026, 12, 16, 2, 12, 39, 0, time.UTC)
	cases := map[string]time.Time{
		"pnpm_store/v11/files/00/ab": packed.Add(-time.Second),
		"mix_deps/jason/mix.exs":     packed,
	}
	for name, want := range cases {
		dest, body := t.TempDir(), []byte("x")
		var archive bytes.Buffer
		tw := tar.NewWriter(&archive)
		if err := tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: 1, ModTime: packed}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write(body)
		_ = tw.Close()
		tr := tar.NewReader(&archive)
		h, err := tr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if err := writeEntry(tr, h, dest); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(filepath.Join(dest, name))
		if err != nil {
			t.Fatal(err)
		}
		if !info.ModTime().Equal(want) {
			t.Errorf("%s modified %s, want %s", name, info.ModTime().UTC(), want)
		}
	}
}
