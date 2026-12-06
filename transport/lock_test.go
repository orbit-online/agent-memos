package transport

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Edits of one store from several processes all land: every edit that
// reports success is in the file. editMu covers the goroutines of one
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
		cmds[i] = exec.Command(os.Args[0], "-test.run=^TestEditAcrossProcesses$")
		cmds[i].Env = append(os.Environ(), "MEMO_TEST_EDIT_STORE="+path,
			"MEMO_TEST_EDIT_PREFIX=p"+strconv.Itoa(i)+"-", "MEMO_TEST_EDIT_START="+start)
		cmds[i].Stdout = &outs[i]
		cmds[i].Stderr = os.Stderr
		if err := cmds[i].Start(); err != nil {
			t.Fatal(err)
		}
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
	if written == 0 {
		t.Error("no edit was written")
	}
}

// An edit waits a bounded time for the lock of another edit, then fails
// and leaves the file as it was.
func TestEditLockWait(t *testing.T) {
	path := writeStore(t, editStore)
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := lockStore(path, real)
	if err != nil {
		t.Fatal(err)
	}
	lockWait = 100 * time.Millisecond
	defer func() { lockWait = 5 * time.Second }()
	svc := New(Setup{Stores: []string{path}})
	_, err = svc.WriteMemo(path, "", MemoEdit{Slug: "n", Instructions: "N."})
	if err == nil || !strings.Contains(err.Error(), "Can't lock "+path+": another process has held the lock") || readFile(t, path) != editStore {
		t.Errorf("edit while locked: %v, file:\n%s", err, readFile(t, path))
	}
	unlock()
	if _, err := svc.WriteMemo(path, "", MemoEdit{Slug: "n", Instructions: "N."}); err != nil {
		t.Errorf("edit once unlocked: %v", err)
	}
}

// A wait for the lock that an edit ends by replacing the store file
// takes the lock again on the new file.
func TestLockAfterReplace(t *testing.T) {
	path := writeStore(t, editStore)
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := lockStore(path, real)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan func())
	go func() {
		u, err := lockStore(path, real)
		if err != nil {
			t.Error(err)
			u = func() {}
		}
		got <- u
	}()
	time.Sleep(50 * time.Millisecond)
	tmp := real + ".new"
	if err := os.WriteFile(tmp, []byte(editStore), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, real); err != nil {
		t.Fatal(err)
	}
	unlock()
	defer (<-got)()
	lockWait = 50 * time.Millisecond
	defer func() { lockWait = 5 * time.Second }()
	if u, err := lockStore(path, real); err == nil {
		u()
		t.Error("the new file was locked twice")
	}
}

func editMany(path string) {
	prefix := os.Getenv("MEMO_TEST_EDIT_PREFIX")
	start, _ := strconv.ParseInt(os.Getenv("MEMO_TEST_EDIT_START"), 10, 64)
	svc := New(Setup{Stores: []string{path}})
	time.Sleep(time.Until(time.Unix(0, start)))
	for i := range 50 {
		slug := prefix + strconv.Itoa(i)
		if _, err := svc.WriteMemo(path, "", MemoEdit{Slug: slug, Instructions: "X."}); err == nil {
			fmt.Println("written:" + slug)
		}
	}
}
