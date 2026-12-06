//go:build unix

package transport

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"golang.org/x/sys/unix"
)

// Unix locks the store file itself, so nothing is left next to it.
func lockPath(real string) string { return real }

// NFS takes an exclusive lock only on a file open for writing. A file
// swapped for a FIFO doesn't block the open.
func openLock(path, real string) (*os.File, error) {
	f, err := os.OpenFile(real, os.O_RDWR|unix.O_NONBLOCK, 0)
	if errors.Is(err, fs.ErrPermission) || errors.Is(err, unix.EROFS) {
		f, err = os.OpenFile(real, os.O_RDONLY|unix.O_NONBLOCK, 0)
	}
	if err != nil {
		return nil, fmt.Errorf("Can't read %s: %s", path, cause(err))
	}
	return f, nil
}

// EBADF is NFS refusing an exclusive lock on a read-only file, which the
// read-only check then refuses to edit.
func tryLock(f *os.File) (bool, error) {
	err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, unix.EWOULDBLOCK):
		return false, nil
	case errors.Is(err, unix.ENOLCK), errors.Is(err, unix.ENOTSUP), errors.Is(err, unix.EOPNOTSUPP), errors.Is(err, unix.EBADF):
		return false, errNoLocks
	}
	return false, err
}

// The store is read through the locked file.
func (l *storeLock) store() (*os.File, func(), error) { return l.f, func() {}, nil }

// Closing the file releases the lock.
func unlockFile(f *os.File, _ string) { f.Close() }
