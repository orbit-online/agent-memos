//go:build unix

package transport

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// Unix locks the store file itself, so nothing is left next to it.
func lockPath(real string) string { return real }

func openLock(path, real string) (*os.File, error) {
	f, err := os.Open(real)
	if err != nil {
		return nil, fmt.Errorf("Can't read %s: %s", path, cause(err))
	}
	return f, nil
}

func tryLock(f *os.File) (bool, error) {
	err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, unix.EWOULDBLOCK):
		return false, nil
	case errors.Is(err, unix.ENOLCK), errors.Is(err, unix.ENOTSUP), errors.Is(err, unix.EOPNOTSUPP):
		return false, errNoLocks
	}
	return false, err
}

// Closing the file releases the lock.
func unlockFile(f *os.File, _ string) { f.Close() }
