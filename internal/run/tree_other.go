//go:build !windows

package run

import (
	"os"
	"os/exec"
	"strconv"
)

type processTree struct{}

func newProcessTree() *processTree { return &processTree{} }

func (*processTree) hold(*os.Process) {}

func (*processTree) end(p *os.Process) error {
	_ = exec.Command("pkill", "-KILL", "-P", strconv.Itoa(p.Pid)).Run()
	return p.Kill()
}

func (*processTree) release() {}
