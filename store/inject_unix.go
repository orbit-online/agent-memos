//go:build unix

package store

import (
	"os/exec"
	"strconv"
	"syscall"
)

func group(cmd *exec.Cmd) (kill func() error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}

func signal(exit *exec.ExitError) string {
	if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return strconv.Itoa(int(ws.Signal())) + " (" + ws.Signal().String() + ")"
	}
	return ""
}
