package store

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestInjectorFor(t *testing.T) {
	all := map[string]Injector{}
	for _, n := range InjectorNames {
		all[n] = Injector{}
	}
	only := func(names ...string) map[string]Injector {
		m := map[string]Injector{}
		for _, n := range names {
			m[n] = Injector{}
		}
		return m
	}
	for _, c := range []struct {
		goos      string
		injectors map[string]Injector
		want      string
	}{
		{"linux", all, "linux"},
		{"darwin", all, "darwin"},
		{"windows", all, "windows"},
		{"freebsd", all, "unix"},
		{"linux", only("darwin", "unix", "default"), "unix"},
		{"windows", only("linux", "unix", "default"), "default"},
		{"windows", only("linux", "unix"), ""},
		{"darwin", only("default"), "default"},
		{"linux", nil, ""},
	} {
		if got := injectorFor(c.goos, c.injectors); got != c.want {
			t.Errorf("%s with %v: %q, want %q", c.goos, c.injectors, got, c.want)
		}
	}
}

// A program memo wrote that the system refuses to run gets a hint; a
// program of the system or a missing interpreter doesn't.
func TestCantStart(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no exec bit")
	}
	bin := t.TempDir()
	start := func(name, text string, mode os.FileMode) error {
		prog := filepath.Join(bin, name)
		if err := os.WriteFile(prog, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
		err := exec.Command(prog).Start()
		if err == nil {
			t.Fatal("started")
		}
		return err
	}
	denied := start("denied", "#!/bin/sh\n", 0o644)
	want := "can't start: " + denied.Error() + " (" + filepath.Dir(bin) + " may forbid running programs: point TMPDIR at a directory that allows them)"
	if got := cantStart(denied, true, bin, "TMPDIR").Error(); got != want {
		t.Errorf("own program: %q, want %q", got, want)
	}
	if got := cantStart(denied, false, bin, "TMPDIR").Error(); got != "can't start: "+denied.Error() {
		t.Errorf("program of the system: %q", got)
	}
	missing := start("missing", "#!/memo-test-no-such-interpreter\n", 0o755)
	if got := cantStart(missing, true, bin, "TMPDIR").Error(); got != "can't start: "+missing.Error() {
		t.Errorf("missing interpreter: %q", got)
	}
}
