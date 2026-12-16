package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/home"
	"github.com/Macioa/imm_stack_install/internal/mobilekit"
)

// buildMobile builds the mobile bundle with an installed tool home (IMM_STACK_HOME, installed from
// the current main bundle): it lists the home's pnpm store, runs -init and -add_mobile in a
// scratch project, and packs the store files -add_mobile added as pnpm_store/ in
// dist/imm_stack_mobile_bundle_<os>_<arch>.tar.gz. -install's mobile tools merge them back.
func buildMobile(bin, out, work string) error {
	store := home.PnpmStore()
	if _, err := os.Stat(home.Manifest()); err != nil {
		return fmt.Errorf("-mobile needs an installed tool home at %s (IMM_STACK_HOME): %w", home.Root(), err)
	}
	_ = os.RemoveAll(work)
	if err := os.MkdirAll(work, 0o755); err != nil {
		return err
	}
	if bin == "" {
		bin = filepath.Join(work, "imm_stack_install"+map[bool]string{true: ".exe"}[runtime.GOOS == "windows"])
		step("building imm_stack_install")
		if err := runIn(".", "go", "build", "-o", bin, "."); err != nil {
			return err
		}
	}
	before, err := listFiles(store)
	if err != nil {
		return err
	}
	step("running -init and -add_mobile")
	if err := runIn(work, bin, "-init", "zqxmobile", "-quick"); err != nil {
		return err
	}
	if err := runIn(filepath.Join(work, "zqxmobile_umbrella"), bin, "-add_mobile"); err != nil {
		return err
	}
	after, err := listFiles(store)
	if err != nil {
		return err
	}
	staging := filepath.Join(work, "staging")
	added := 0
	for rel := range after {
		if before[rel] {
			continue
		}
		if err := copyFile(filepath.Join(store, rel), filepath.Join(staging, "pnpm_store", rel)); err != nil {
			return err
		}
		added++
	}
	if added == 0 {
		return fmt.Errorf("-add_mobile added nothing to %s", store)
	}
	fmt.Printf("%d store files added by -add_mobile\n", added)
	step("packing")
	return pack(staging, out, mobilekit.ArchiveName())
}

// runIn runs the binary with no browser page and empty answers to any prompt.
func runIn(dir, name string, args ...string) error {
	fmt.Println("$ " + name + " " + strings.Join(args, " "))
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "IMM_STACK_NO_BROWSER=1")
	cmd.Stdin = strings.NewReader(strings.Repeat("\n", 8))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
