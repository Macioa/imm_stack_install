package install

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func bundledMix(t *testing.T) {
	root := t.TempDir()
	t.Setenv("IMM_STACK_HOME", root)
	writeFile(t, filepath.Join(root, "mix/archives/hex-2.8.0/hex-2.8.0/ebin/hex.app"), "bundled")
	writeFile(t, filepath.Join(root, "mix/archives/phx_new-1.8.17/phx_new.app"), "bundled")
	writeFile(t, filepath.Join(root, "mix/elixir/1-20-otp-29/rebar3"), "bundled")
}

func TestShareHexFillsAnEmptyMixHome(t *testing.T) {
	bundledMix(t)
	own := filepath.Join(t.TempDir(), "mix")
	t.Setenv("MIX_HOME", own)
	if err := shareHexWithUserMix(); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"archives/hex-2.8.0/hex-2.8.0/ebin/hex.app", "elixir/1-20-otp-29/rebar3"} {
		if _, err := os.Stat(filepath.Join(own, f)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(own, "archives/phx_new-1.8.17")); err == nil {
		t.Fatal("phx_new was copied")
	}
}

func TestShareHexLeavesTheUsersHexAlone(t *testing.T) {
	bundledMix(t)
	own := t.TempDir()
	t.Setenv("MIX_HOME", own)
	writeFile(t, filepath.Join(own, "archives/hex-2.5.0/hex.app"), "own")
	if err := shareHexWithUserMix(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(own, "archives/hex-2.8.0")); err == nil {
		t.Fatal("a second Hex was added")
	}
}
