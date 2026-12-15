package install

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/Macioa/imm_stack_install/internal/home"
)

// immgitName is the bundled binary's file name: immgit, or immgit.exe on Windows.
func immgitName() string { return "immgit" + map[string]string{"windows": ".exe"}[runtime.GOOS] }

// LinkImmgit copies the bundled immgit next to the running imm_stack_install binary, a folder the
// install scripts already put on PATH, so shells, agents and the ImmutableStack MCP git tool find it.
func LinkImmgit() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return copyImmgit(filepath.Join(home.Toolchain(), "bin"), filepath.Dir(exe))
}

// copyImmgit copies immgit from the bundle's bin dir into dest, replacing any older copy.
func copyImmgit(bundleBin, dest string) error {
	src := filepath.Join(bundleBin, immgitName())
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("bundle has no immgit (%s): %w", src, err)
	}
	defer in.Close()
	target := filepath.Join(dest, immgitName())
	// Write beside the target, then rename: replaces a copy that is in use (Windows) without a partial file
	tmp := target + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	_ = os.Remove(target)
	return os.Rename(tmp, target)
}
