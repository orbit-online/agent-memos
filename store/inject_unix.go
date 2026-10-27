//go:build unix

package store

import (
	"os/exec"
	"syscall"
)

// group starts the injector in a process group of its own and returns
// what kills the group, so that what it starts ends with it.
func group(cmd *exec.Cmd) (kill func() error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
