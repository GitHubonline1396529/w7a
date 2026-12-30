//go:build windows

package tools

import (
	"os/exec"
	"strconv"
	"syscall"
)

var (
	kernel32Job                  = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObjectW         = kernel32Job.NewProc("CreateJobObjectW")
	procAssignProcessToJobObject = kernel32Job.NewProc("AssignProcessToJobObject")
	procTerminateJobObject       = kernel32Job.NewProc("TerminateJobObject")
	procCloseHandle              = kernel32Job.NewProc("CloseHandle")
)

type processJob struct {
	handle syscall.Handle
}

func newProcessJob() *processJob {
	h, _, _ := procCreateJobObjectW.Call(0, 0)
	if h == 0 {
		return nil
	}
	return &processJob{handle: syscall.Handle(h)}
}

func (j *processJob) assign(pid int) bool {
	if j == nil || j.handle == 0 || pid <= 0 {
		return false
	}
	// AssignProcessToJobObject needs PROCESS_SET_QUOTA | PROCESS_TERMINATE.
	const access = 0x0100 | 0x0001
	handle, err := syscall.OpenProcess(access, false, uint32(pid))
	if err != nil {
		return false
	}
	defer procCloseHandle.Call(uintptr(handle))
	ok, _, _ := procAssignProcessToJobObject.Call(uintptr(j.handle), uintptr(handle))
	return ok != 0
}

func (j *processJob) kill() {
	if j == nil || j.handle == 0 {
		return
	}
	procTerminateJobObject.Call(uintptr(j.handle), 1)
}

func (j *processJob) close() {
	if j == nil || j.handle == 0 {
		return
	}
	procCloseHandle.Call(uintptr(j.handle))
	j.handle = 0
}

// killProcessTree is the fallback when the child could not be assigned to a
// job (for example because it was already inside another job).
func killProcessTree(pid int) {
	if pid <= 0 {
		return
	}
	cmd := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid))
	_ = cmd.Run()
}

// windowsCmd builds cmd.exe /d /s /c "<command>" with an explicit CmdLine so
// Go's generic argument quoting does not fight cmd.exe's own quote rules.
func windowsCmd(command string) *exec.Cmd {
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /s /c "` + command + `"`}
	return cmd
}
