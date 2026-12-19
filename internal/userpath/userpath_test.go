package userpath

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func powershell(t *testing.T, command string) string {
	t.Helper()
	out, err := exec.Command("powershell", "-NoProfile", "-Command", command).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestUpdateAppendsOnceAndKeepsExistingEntries(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the user PATH registry value is Windows only")
	}
	key := `HKCU:\Software\imm_stack_userpath_test`
	powershell(t, `New-Item '`+key+`' -Force | Out-Null; Set-ItemProperty '`+key+`' Path '%USERPROFILE%\bin;C:\node\' -Type ExpandString`)
	t.Cleanup(func() { powershell(t, `Remove-Item '`+key+`' -Recurse`) })
	dirs := []string{`C:\node`, `C:\Users\Zoë\erlang\bin`, `C:\elixir\bin`}
	read := func() string {
		return powershell(t, `[Console]::OutputEncoding = [Text.Encoding]::UTF8; (Get-Item '`+key+`').GetValue('Path', '', 'DoNotExpandEnvironmentNames')`)
	}

	if n, err := update(key, dirs, ""); n != 2 || err != nil {
		t.Fatal(n, err)
	}
	if got := read(); got != `%USERPROFILE%\bin;C:\node\` {
		t.Fatal("a check changed PATH: " + got)
	}
	if n, err := update(key, dirs, "1"); n != 2 || err != nil {
		t.Fatal(n, err)
	}
	if got := read(); got != `%USERPROFILE%\bin;C:\node\;C:\Users\Zoë\erlang\bin;C:\elixir\bin` {
		t.Fatal(got)
	}
	if n, err := update(key, dirs, "1"); n != 0 || err != nil {
		t.Fatal(n, err)
	}
}
