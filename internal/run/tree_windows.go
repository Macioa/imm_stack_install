package run

import (
	"os"
	"syscall"
)

const processSetQuotaAndTerminate = 0x0100 | 0x0001

var (
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	createJobObject    = kernel32.NewProc("CreateJobObjectW")
	assignProcessToJob = kernel32.NewProc("AssignProcessToJobObject")
	terminateJobObject = kernel32.NewProc("TerminateJobObject")
)

type processTree struct{ job syscall.Handle }

func newProcessTree() *processTree {
	job, _, _ := createJobObject.Call(0, 0)
	return &processTree{job: syscall.Handle(job)}
}

func (t *processTree) hold(p *os.Process) {
	handle, err := syscall.OpenProcess(processSetQuotaAndTerminate, false, uint32(p.Pid))
	if err != nil {
		return
	}
	defer syscall.CloseHandle(handle)
	_, _, _ = assignProcessToJob.Call(uintptr(t.job), uintptr(handle))
}

func (t *processTree) end(p *os.Process) error {
	_, _, _ = terminateJobObject.Call(uintptr(t.job), 1)
	return p.Kill()
}

func (t *processTree) release() { _ = syscall.CloseHandle(t.job) }
