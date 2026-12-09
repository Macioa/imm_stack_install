package install

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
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
	want := ""
	if sum, _, err := open(src + ".sha256"); err == nil {
		raw, _ := io.ReadAll(sum)
		sum.Close()
		if f := strings.Fields(string(raw)); len(f) > 0 {
			want = f[0]
		}
	}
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
	_ = os.RemoveAll(dest)
	return os.Rename(staging, dest)
}
