package cleanup

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Macioa/imm_stack_install/internal/home"
)

func TestRunRemovesLeftoversAndKeepsTheInstall(t *testing.T) {
	root := filepath.Join(t.TempDir(), "h")
	t.Setenv("IMM_STACK_HOME", root)
	for _, d := range append(Targets(), home.Toolchain()) {
		_ = os.MkdirAll(d, 0o755)
		_ = os.WriteFile(filepath.Join(d, "f"), make([]byte, 2<<20), 0o644)
	}
	msg, err := Run()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range Targets() {
		if _, err := os.Stat(d); !os.IsNotExist(err) {
			t.Fatalf("%s still there", d)
		}
	}
	if _, err := os.Stat(home.Toolchain()); err != nil {
		t.Fatal("toolchain removed")
	}
	if msg != "freed 10 MB" {
		t.Fatalf("got %q", msg)
	}
}
