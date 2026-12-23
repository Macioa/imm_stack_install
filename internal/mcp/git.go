package mcp

// Ports mcp/git.ts: the MCP git tool always runs from the project home, the umbrella root found by
// walking up from cwd (the folder with apps/ and mix.exs), or cwd itself when there is no umbrella
// above it. When the gitDom setting is set it runs immgit, which sends each app's changes to the
// app's own repo; otherwise plain git.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Macioa/imm_stack_install/internal/settings"
)

func isUmbrella(dir string) bool {
	_, apps := os.Stat(filepath.Join(dir, "apps"))
	_, mix := os.Stat(filepath.Join(dir, "mix.exs"))
	return apps == nil && mix == nil
}

// nearestUmbrellaRoot is the nearest umbrella root at or above dir, or "" at the filesystem root.
func nearestUmbrellaRoot(dir string) string {
	switch {
	case isUmbrella(dir):
		return dir
	case filepath.Dir(dir) == dir:
		return ""
	}
	return nearestUmbrellaRoot(filepath.Dir(dir))
}

// ProjectHome ports projectHome.
func ProjectHome(cwd string) string {
	abs, _ := filepath.Abs(cwd)
	if home := nearestUmbrellaRoot(abs); home != "" {
		return home
	}
	return abs
}

// gitDomainOrEmpty is the gitDom setting, or "" when unset or "false".
func gitDomainOrEmpty() string {
	if d := settings.Get("gitDom"); d != "false" {
		return d
	}
	return ""
}

// gitBin is "immgit" when gitDom is set, else "git".
func gitBin() string {
	if gitDomainOrEmpty() != "" {
		return "immgit"
	}
	return "git"
}

// gitExe resolves immgit to the copy -install puts next to this binary when it is there
// (internal/install/immgit.go), else the name on PATH.
func gitExe(name string) string {
	if name != "immgit" {
		return name
	}
	exe, _ := os.Executable()
	local := filepath.Join(filepath.Dir(exe), "immgit"+map[string]string{"windows": ".exe"}[runtime.GOOS])
	if _, err := os.Stat(local); err == nil {
		return local
	}
	if p, err := exec.LookPath("immgit"); err == nil {
		return p
	}
	return name
}

func gitTool(in Input, onLine func(string)) map[string]any {
	cwd, argv := str(in["cwd"]), []string{}
	if arr, ok := in["args"].([]any); ok {
		for _, a := range arr {
			argv = append(argv, str(a))
		}
	}
	if cwd == "" || len(argv) == 0 {
		return textResult("git needs cwd and args", true)
	}
	home, name := ProjectHome(cwd), gitBin()
	code, tail := runBin(gitExe(name), argv, home, onLine)
	return textResult(fmt.Sprintf("$ %s %s   (in %s)\nexit code: %d\n\n%s", name, strings.Join(argv, " "), home, code, tail), code != 0)
}
