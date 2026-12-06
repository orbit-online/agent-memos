package transport

import (
	"errors"
	"fmt"
	"os"
	"time"
)

// lockWait bounds the wait for an edit of another process, which takes
// milliseconds.
var lockWait = 5 * time.Second

// errNoLocks is a file system that doesn't support locks.
var errNoLocks = errors.New("no locks")

// lockStore locks the store file at real against edits of other
// processes, from reading it to replacing it. On a file system without
// locks it locks nothing. Errors name the store by path.
func lockStore(path, real string) (unlock func(), err error) {
	deadline := time.Now().Add(lockWait)
	f, err := openLock(path, real)
	if err != nil {
		return nil, err
	}
	for {
		held, err := tryLock(f)
		switch {
		case errors.Is(err, errNoLocks):
			f.Close()
			return func() {}, nil
		case err != nil:
			f.Close()
			return nil, fmt.Errorf("Can't lock %s: %s", path, cause(err))
		case held && sameFile(f, lockPath(real)):
			return func() { unlockFile(f, real) }, nil
		case held:
			// The edit that held the lock replaced the file, so f is
			// the file replaced.
			f.Close()
			if f, err = openLock(path, real); err != nil {
				return nil, err
			}
		case time.Now().After(deadline):
			f.Close()
			return nil, fmt.Errorf("Can't lock %s: another process has held the lock for %s; try the edit again", path, lockWait)
		default:
			time.Sleep(5 * time.Millisecond)
		}
	}
}

func sameFile(f *os.File, path string) bool {
	a, err := f.Stat()
	if err != nil {
		return false
	}
	b, err := os.Stat(path)
	return err == nil && os.SameFile(a, b)
}
