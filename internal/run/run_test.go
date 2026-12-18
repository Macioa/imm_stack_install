package run

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTimeoutEndsTheWholeCommand(t *testing.T) {
	t.Setenv("IMM_STACK_HOME", t.TempDir())
	started, dir := time.Now(), t.TempDir()
	_, err := Shell(dir, "echo begun && (sleep 5; echo late > late.txt)", Opts{Quiet: true, Timeout: 2 * time.Second})
	if err == nil || !strings.Contains(err.Error(), "stopped after 2s") || !strings.Contains(err.Error(), "begun") {
		t.Fatal(err)
	}
	if took := time.Since(started); took > 5*time.Second {
		t.Fatalf("took %s", took)
	}
	time.Sleep(5 * time.Second)
	if _, err := os.Stat(filepath.Join(dir, "late.txt")); err == nil {
		t.Fatal("the command kept running after its time limit")
	}
}

func TestLeftoverChildHoldingTheOutputDoesNotBlock(t *testing.T) {
	t.Setenv("IMM_STACK_HOME", t.TempDir())
	started := time.Now()
	out, err := Shell(t.TempDir(), "(sleep 60 &) ; echo done", Opts{Quiet: true, Timeout: time.Minute})
	if err != nil || !strings.Contains(out, "done") {
		t.Fatal(out, err)
	}
	if took := time.Since(started); took > closeOutputWithin+10*time.Second {
		t.Fatalf("took %s", took)
	}
}

func TestQuietTeeReceivesTheOutput(t *testing.T) {
	t.Setenv("IMM_STACK_HOME", t.TempDir())
	var tee bytes.Buffer
	out, err := Shell(t.TempDir(), "echo hello", Opts{Quiet: true, QuietTee: &tee})
	if err != nil || out != tee.String() || !strings.Contains(out, "hello") {
		t.Fatal(out, tee.String(), err)
	}
}
