package install

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/home"
)

// Relocate points the bundled Erlang at its new install dir.
//   - Windows: erl.ini in erts-*/bin and bin carries Bindir/Rootdir (as start_windows.ps1 writes)
//   - macOS/Linux: the OTP Install script rewrites ROOTDIR in the bin scripts; builds without one
//     (macOS precompiled OTP) find their root from the script path and need nothing
func Relocate() error {
	root := filepath.Join(home.Toolchain(), "erlang")
	switch runtime.GOOS {
	case "windows":
		return relocateWindows(root)
	default:
		return relocateUnix(root)
	}
}

func relocateWindows(root string) error {
	erts, _ := filepath.Glob(filepath.Join(root, "erts-*"))
	if len(erts) == 0 {
		return fmt.Errorf("erts not found in %s", root)
	}
	bin := filepath.Join(erts[0], "bin")
	esc := func(s string) string { return strings.ReplaceAll(s, `\`, `\\`) }
	ini := "[erlang]\r\nBindir=" + esc(bin) + "\r\nProgname=erl\r\nRootdir=" + esc(root) + "\r\n"
	for _, dir := range []string{bin, filepath.Join(root, "bin")} {
		if err := os.WriteFile(filepath.Join(dir, "erl.ini"), []byte(ini), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func relocateUnix(root string) error {
	otp := filepath.Join(root, "lib", "erlang")
	if _, err := os.Stat(filepath.Join(otp, "Install")); err != nil {
		otp = root
	}
	// Builds without an Install script (macOS precompiled OTP) locate their root from $0 (find_rootdir)
	if _, err := os.Stat(filepath.Join(otp, "Install")); err != nil {
		return nil
	}
	cmd := exec.Command(filepath.Join(otp, "Install"), "-minimal", otp)
	cmd.Dir = otp
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("relocating erlang: %w\n%s", err, out)
	}
	return nil
}
