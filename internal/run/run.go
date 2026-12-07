// Package run executes shell commands with the pinned toolchain env (ports runners/index.ts).
package run

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/Macioa/imm_stack_install/internal/history"
	"github.com/Macioa/imm_stack_install/internal/home"
	"github.com/Macioa/imm_stack_install/internal/logx"
)

type Opts struct {
	Env            []string // extra KEY=VALUE pairs
	ResolveOnError bool     // never fail on a non-zero exit
	Quiet          bool     // capture output instead of streaming it
	Caller         string
}

// Shell runs one command line through the platform shell in dir.
func Shell(dir, command string, o Opts) (string, error) {
	history.Command(command, dir, o.Caller)
	logx.Log(6, "", "$ "+command)
	_ = os.MkdirAll(dir, 0o755)
	cmd := shellCmd(command)
	cmd.Dir = dir
	cmd.Env = append(home.Env(), o.Env...)
	var buf bytes.Buffer
	switch {
	case o.Quiet:
		cmd.Stdout, cmd.Stderr = &buf, &buf
	default:
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	}
	started := time.Now()
	err := cmd.Run()
	if os.Getenv("IMM_STACK_TRACE") != "" {
		fmt.Fprintf(os.Stderr, "[trace] %5.2fs %s (%s)\n", time.Since(started).Seconds(), command, o.Caller)
		// A slow quiet command's own output says where its time went (with MIX_DEBUG=1 for mix)
		if o.Quiet && time.Since(started) > 3*time.Second {
			fmt.Fprintf(os.Stderr, "[trace output]\n%s\n", buf.String())
		}
	}
	if err != nil && !o.ResolveOnError {
		return buf.String(), fmt.Errorf("%s (in %s): %w\n%s", command, dir, err, buf.String())
	}
	return buf.String(), nil
}

// All runs commands in order and stops on the first failure.
func All(dir string, commands []string, o Opts) error {
	for _, c := range commands {
		if _, err := Shell(dir, c, o); err != nil {
			return err
		}
	}
	return nil
}

func shellCmd(command string) *exec.Cmd {
	if runtime.GOOS != "windows" {
		return exec.Command("sh", "-c", command)
	}
	if bash := gitBash(); bash != "" {
		return exec.Command(bash, "-c", command)
	}
	return exec.Command("cmd", "/C", command)
}

// The TS tool runs commands through Git Bash on Windows; the port does too when it is present.
func gitBash() string {
	candidates := []string{
		os.Getenv("ProgramW6432") + `\Git\bin\bash.exe`,
		os.Getenv("ProgramFiles") + `\Git\bin\bash.exe`,
		os.Getenv("LOCALAPPDATA") + `\Programs\Git\bin\bash.exe`,
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}
