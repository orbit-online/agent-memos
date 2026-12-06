//go:build unix

package transport

import "golang.org/x/sys/unix"

// moveNew gives the file at from the name to, and fails when to exists.
// A rename would replace it, so to is a hard link that the caller
// removes from after.
func moveNew(from, to string) error { return unix.Link(from, to) }
