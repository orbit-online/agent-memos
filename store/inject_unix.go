//go:build unix

package store

import (
	"os/exec"
	"strconv"
	"syscall"
)

// group starts the injector in a process group of its own and returns
// what kills the group, so that what it starts ends with it.
func group(cmd *exec.Cmd) (kill func() error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}

// signal names the signal that killed a process, or is "".
func signal(exit *exec.ExitError) string {
	if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return strconv.Itoa(int(ws.Signal())) + " (" + ws.Signal().String() + ")"
	}
	return ""
}
