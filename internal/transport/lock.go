package transport

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"time"
)

// lockWait bounds the wait for an edit of another process, which takes
// milliseconds.
var lockWait = 5 * time.Second

// errNoLocks is a file system that doesn't support locks.
var errNoLocks = errors.New("no locks")

// busyError is a lock file that another process may be removing. It
// holds the error of the open, reported if the open never succeeds.
type busyError struct{ error }

type storeLock struct {
	f    *os.File
	real string
}

// lockStore locks the store file at real against edits of other
// processes, from reading it to replacing it. On a file system without
// locks it locks nothing. Errors name the store by path.
func lockStore(path, real string) (*storeLock, error) {
	deadline := time.Now().Add(lockWait)
	var f *os.File
	opened := false
	for {
		var err error
		if f == nil {
			if f, err = openLock(path, real); err == nil {
				opened = true
			}
		}
		held := false
		if err == nil {
			if held, err = tryLock(f); err != nil && !errors.Is(err, errNoLocks) {
				err = fmt.Errorf("Can't lock %s: %s", path, cause(err))
			}
		}
		switch {
		case errors.Is(err, errNoLocks), held && sameFile(f, lockPath(real)):
			return &storeLock{f, real}, nil
		case errors.As(err, new(busyError)):
		case err != nil:
			if f != nil {
				f.Close()
			}
			return nil, err
		case held:
			// The edit that held the lock replaced the file, so f is
			// the file replaced.
			f.Close()
			f = nil
			continue
		}
		if time.Now().After(deadline) {
			if f != nil {
				f.Close()
			}
			if !opened {
				// Most likely a directory the user can't write.
				return nil, err
			}
			return nil, fmt.Errorf("Can't lock %s: another process has held the lock for %s; try the edit again", path, lockWait)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (l *storeLock) unlock() { unlockFile(l.f, l.real) }

// read returns the store file as locked, and its content if it is a
// regular file.
func (l *storeLock) read() (fs.FileInfo, []byte, error) {
	f, done, err := l.store()
	if err != nil {
		return nil, nil, err
	}
	defer done()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return info, nil, err
	}
	src, err := io.ReadAll(f)
	return info, src, err
}

func sameFile(f *os.File, path string) bool {
	a, err := f.Stat()
	if err != nil {
		return false
	}
	b, err := os.Stat(path)
	return err == nil && os.SameFile(a, b)
}
