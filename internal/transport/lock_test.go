package transport

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Edits of one store from several processes all land: every edit
// succeeds and is in the file. editMu covers the goroutines of one
// process, so the edits run in copies of the test binary.
func TestEditAcrossProcesses(t *testing.T) {
	if path := os.Getenv("MEMO_TEST_EDIT_STORE"); path != "" {
		editMany(path)
		return
	}
	const procs = 4
	path := writeStore(t, "-- store/properties --\nversion=1.0\nname=a.memo\n")
	start := strconv.FormatInt(time.Now().Add(500*time.Millisecond).UnixNano(), 10)
	cmds := make([]*exec.Cmd, procs)
	outs := make([]bytes.Buffer, procs)
	for i := range cmds {
		cmd := exec.Command(os.Args[0], "-test.run=^TestEditAcrossProcesses$")
		cmd.Env = append(os.Environ(), "MEMO_TEST_EDIT_STORE="+path,
			"MEMO_TEST_EDIT_PREFIX=p"+strconv.Itoa(i)+"-", "MEMO_TEST_EDIT_START="+start)
		cmd.Stdout = &outs[i]
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		cmds[i] = cmd
		t.Cleanup(func() {
			if cmd.ProcessState == nil {
				cmd.Process.Kill()
				cmd.Wait()
			}
		})
	}
	for _, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			t.Fatal(err)
		}
	}
	file := readFile(t, path)
	written := 0
	for _, out := range outs {
		for slug := range strings.FieldsSeq(out.String()) {
			if slug, ok := strings.CutPrefix(slug, "written:"); ok {
				written++
				if !strings.Contains(file, "-- "+slug+"/instructions --\n") {
					t.Errorf("memo %s was reported written but isn't in the file", slug)
				}
			}
		}
	}
	if written != procs*edits {
		t.Errorf("%d edits were written, want %d", written, procs*edits)
	}
}

const edits = 50

func lockFor(t *testing.T, path string) (string, *storeLock) {
	t.Helper()
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	l, err := lockStore(path, real)
	if err != nil {
		t.Fatal(err)
	}
	return real, l
}

// replace renames a copy of the file with src and perm over it.
func replace(t *testing.T, real, src string, perm os.FileMode) {
	t.Helper()
	tmp := real + ".new"
	if err := os.WriteFile(tmp, []byte(src), perm); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, real); err != nil {
		t.Fatal(err)
	}
}

// An edit waits a bounded time for the lock of another edit, then fails
// and leaves the file as it was.
func TestEditLockWait(t *testing.T) {
	path := writeStore(t, editStore)
	_, l := lockFor(t, path)
	lockWait = 100 * time.Millisecond
	defer func() { lockWait = 5 * time.Second }()
	svc := New(Setup{Stores: []string{path}})
	_, err := svc.WriteMemo(path, "", MemoEdit{Slug: "n", Instructions: "N."})
	if err == nil || !strings.Contains(err.Error(), "Can't lock "+path+": another process has held the lock") || readFile(t, path) != editStore {
		t.Errorf("edit while locked: %v, file:\n%s", err, readFile(t, path))
	}
	l.unlock()
	if _, err := svc.WriteMemo(path, "", MemoEdit{Slug: "n", Instructions: "N."}); err != nil {
		t.Errorf("edit once unlocked: %v", err)
	}
}

// A wait for the lock that an edit ends by replacing the store file
// takes the lock again on the new file.
func TestLockAfterReplace(t *testing.T) {
	path := writeStore(t, editStore)
	real, l := lockFor(t, path)
	got := make(chan *storeLock)
	go func() {
		l, err := lockStore(path, real)
		if err != nil {
			t.Error(err)
		}
		got <- l
	}()
	time.Sleep(50 * time.Millisecond)
	replace(t, real, editStore, 0o640)
	l.unlock()
	if l := <-got; l != nil {
		defer l.unlock()
	}
	lockWait = 50 * time.Millisecond
	defer func() { lockWait = 5 * time.Second }()
	if l, err := lockStore(path, real); err == nil {
		l.unlock()
		t.Error("the new file was locked twice")
	}
}

// An edit that waited for the lock writes the file as it is once the
// lock is held, with its permissions.
func TestEditAfterWait(t *testing.T) {
	path := writeStore(t, editStore)
	real, l := lockFor(t, path)
	done := make(chan error)
	go func() {
		_, err := New(Setup{Stores: []string{path}}).WriteMemo(path, "", MemoEdit{Slug: "n", Instructions: "N."})
		done <- err
	}()
	time.Sleep(50 * time.Millisecond)
	replace(t, real, editStore+"-- z/instructions --\nZ.\n", 0o600)
	l.unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); got != editStore+"-- z/instructions --\nZ.\n-- n/instructions --\nN.\n" {
		t.Errorf("file:\n%s", got)
	}
	// Windows has no permission bits to keep.
	if fi, err := os.Stat(path); runtime.GOOS != "windows" && (err != nil || fi.Mode().Perm() != 0o600) {
		t.Errorf("mode %v %v, want 0600", fi.Mode(), err)
	}
}

// A copy with the same bytes renamed over the store during an edit
// refuses the edit, since another edit could lock the copy meanwhile.
func TestEditCopyRenamedOver(t *testing.T) {
	path := writeStore(t, editStore)
	beforeRename = func(p string) { replace(t, p, editStore, 0o640) }
	defer func() { beforeRename = func(string) {} }()
	_, err := New(Setup{Stores: []string{path}}).WriteMemo(path, "", MemoEdit{Slug: "n", Instructions: "N."})
	if !errors.Is(err, ErrChanged) || readFile(t, path) != editStore {
		t.Errorf("edit: %v, file:\n%s", err, readFile(t, path))
	}
}

func editMany(path string) {
	prefix := os.Getenv("MEMO_TEST_EDIT_PREFIX")
	start, _ := strconv.ParseInt(os.Getenv("MEMO_TEST_EDIT_START"), 10, 64)
	// No edit gives up: on a busy machine the others can hold the lock past the usual wait
	lockWait = time.Minute
	svc := New(Setup{Stores: []string{path}})
	time.Sleep(time.Until(time.Unix(0, start)))
	for i := range edits {
		slug := prefix + strconv.Itoa(i)
		if _, err := svc.WriteMemo(path, "", MemoEdit{Slug: slug, Instructions: "X."}); err != nil {
			fmt.Fprintln(os.Stderr, slug+":", err)
		} else {
			fmt.Println("written:" + slug)
		}
	}
}
