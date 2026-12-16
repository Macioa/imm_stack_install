// Package cleanup removes what the installer downloaded but no longer needs: the dev kit
// installers (installed apps stay installed) and install leftovers (an unfinished download's
// .partial staging dirs and the previous install kept as .old). The toolchain, snapshot and
// stores stay.
//
//	cleanup.Run() // "freed 812 MB"
package cleanup

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Macioa/imm_stack_install/internal/devkit"
	"github.com/Macioa/imm_stack_install/internal/home"
	"github.com/Macioa/imm_stack_install/internal/mobilekit"
)

// Targets lists what Run removes.
func Targets() []string {
	return []string{
		devkit.Dir(), devkit.Dir() + ".partial",
		home.Root() + ".partial", home.Root() + ".old",
		mobilekit.Dir() + ".partial",
	}
}

// Run removes every target and returns a short summary.
func Run() (string, error) {
	freed := int64(0)
	for _, t := range Targets() {
		freed += size(t)
		if err := os.RemoveAll(t); err != nil {
			return "", err
		}
	}
	msg := fmt.Sprintf("freed %d MB", freed>>20)
	fmt.Println("  clean up: " + msg)
	return msg, nil
}

func size(root string) int64 {
	n := int64(0)
	_ = filepath.WalkDir(root, func(_ string, e fs.DirEntry, err error) error {
		if err == nil && e.Type().IsRegular() {
			if info, infoErr := e.Info(); infoErr == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}
