package install

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/progress"
)

// Unpack streams the tar.gz at src into dest with a download bar, checks it against src+".sha256"
// when that file exists, and replaces dest only once the archive is complete and verified.
func Unpack(src, dest, label string) error {
	body, size, err := open(src)
	if err != nil {
		return err
	}
	defer body.Close()
	want := remoteSum(src)
	staging := dest + ".partial"
	_ = os.RemoveAll(staging)
	bar, hash := progress.New(label, size), sha256.New()
	if err := extract(io.TeeReader(bar.Reader(body), hash), staging); err != nil {
		return err
	}
	bar.Finish()
	if got := hex.EncodeToString(hash.Sum(nil)); want != "" && got != want {
		_ = os.RemoveAll(staging)
		return fmt.Errorf("checksum mismatch for %s: got %s want %s", src, got, want)
	}
	_ = os.WriteFile(stampFile(staging), []byte(want), 0o644)
	_ = os.RemoveAll(dest)
	return os.Rename(staging, dest)
}

// stampFile records the sha256 of the archive a dir was unpacked from.
func stampFile(dir string) string { return filepath.Join(dir, ".archive_sha256") }

// remoteSum reads src+".sha256" ("" when it is missing or unreadable).
func remoteSum(src string) string {
	body, _, err := open(src + ".sha256")
	if err != nil {
		return ""
	}
	defer body.Close()
	raw, _ := io.ReadAll(body)
	if f := strings.Fields(string(raw)); len(f) > 0 {
		return f[0]
	}
	return ""
}

// Current reports whether dest already holds the archive at src: its stamp matches the published
// sha256. Offline (no published sum) an unpacked dest counts as current, so nothing re-downloads.
func Current(src, dest string) bool {
	have, err := os.ReadFile(stampFile(dest))
	if err != nil {
		return false
	}
	want := remoteSum(src)
	return want == "" || strings.TrimSpace(string(have)) == want
}
