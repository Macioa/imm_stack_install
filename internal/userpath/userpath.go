// Package userpath adds folders to the end of the Windows user PATH, so terminals opened afterwards
// find the bundled mix, node and pnpm. Folders already on it stay first, so a user's own tools win.
// PowerShell reads and writes the registry value in one step, which keeps entries such as
// %USERPROFILE%\bin unexpanded and non-ASCII folder names intact.
//
//	missing, err := userpath.Missing(home.Bins())
//	err = userpath.Append(home.Bins())
package userpath

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

const (
	userEnvironment = `HKCU:\Environment`
	script          = `
$ErrorActionPreference = 'Stop'
$old = @((Get-Item $env:IMM_PATH_KEY).GetValue('Path', '', 'DoNotExpandEnvironmentNames') -split ';' | Where-Object { $_ })
$known = @($old | ForEach-Object { [Environment]::ExpandEnvironmentVariables($_).TrimEnd('\') })
$missing = @($env:IMM_PATH_DIRS -split ';' | Where-Object { $known -notcontains $_.TrimEnd('\') })
if ($missing.Count -and $env:IMM_PATH_WRITE) {
  Set-ItemProperty $env:IMM_PATH_KEY Path (($old + $missing) -join ';') -Type ExpandString
  [Environment]::SetEnvironmentVariable('IMM_STACK_PATH_CHANGED', $null, 'User')
}
$missing.Count`
)

func Missing(dirs []string) (int, error) { return update(userEnvironment, dirs, "") }

func Append(dirs []string) error {
	_, err := update(userEnvironment, dirs, "1")
	return err
}

func update(key string, dirs []string, write string) (int, error) {
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(os.Environ(), "IMM_PATH_KEY="+key, "IMM_PATH_DIRS="+strings.Join(dirs, ";"), "IMM_PATH_WRITE="+write)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("user PATH: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return strconv.Atoi(strings.TrimSpace(string(out)))
}
