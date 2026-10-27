//go:build !unix

package store

import "os/exec"

// group returns what kills the injector. Killing what it starts too
// would take a job object on Windows.
func group(cmd *exec.Cmd) (kill func() error) {
	return func() error { return cmd.Process.Kill() }
}

// signal is "": only unix kills a process by a signal.
func signal(*exec.ExitError) string { return "" }
