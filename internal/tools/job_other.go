//go:build !windows

package tools

import "os/exec"

type processJob struct{}

func newProcessJob() *processJob          { return nil }
func (j *processJob) assign(pid int) bool { return false }
func (j *processJob) kill()               {}
func (j *processJob) close()              {}
func killProcessTree(pid int)             {}
func windowsCmd(command string) *exec.Cmd { return nil }
