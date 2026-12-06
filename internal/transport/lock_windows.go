package transport

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Windows can't rename over a file another handle has open, so the lock
// is on a file next to the store.
func lockPath(real string) string {
	return filepath.Join(filepath.Dir(real), "."+filepath.Base(real)+".lock")
}

// The open fails while another process removes the lock file, with the
// same ERROR_ACCESS_DENIED as for a directory the user can't write.
func openLock(path, real string) (*os.File, error) {
	f, err := os.OpenFile(lockPath(real), os.O_RDWR|os.O_CREATE, 0o644)
	if err == nil {
		return f, nil
	}
	busy := errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED)
	err = fmt.Errorf("Can't write next to %s: %s", path, cause(err))
	if busy {
		return nil, busyError{err}
	}
	return nil, err
}

func tryLock(f *os.File) (bool, error) {
	err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, new(windows.Overlapped))
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, windows.ERROR_LOCK_VIOLATION):
		return false, nil
	case errors.Is(err, windows.ERROR_NOT_SUPPORTED), errors.Is(err, windows.ERROR_INVALID_FUNCTION):
		return false, errNoLocks
	}
	return false, err
}

// The store is read through a handle of its own, closed before the
// rename.
func (l *storeLock) store() (*os.File, func(), error) {
	f, err := os.Open(l.real)
	if err != nil {
		return nil, nil, err
	}
	return f, func() { f.Close() }, nil
}

// os.OpenFile shares no delete access, so the removal fails while
// another process has the lock file open to wait for the lock, and that
// process removes it later.
func unlockFile(f *os.File, real string) {
	windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, new(windows.Overlapped))
	f.Close()
	os.Remove(lockPath(real))
}
