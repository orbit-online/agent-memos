package store

import (
	"testing"
	"time"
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

func TestInjectTimeoutFor(t *testing.T) {
	for goos, want := range map[string]time.Duration{"linux": 5 * time.Second, "darwin": 5 * time.Second, "freebsd": 5 * time.Second, "windows": 30 * time.Second} {
		if got := injectTimeoutFor(goos); got != want {
			t.Errorf("%s: %v, want %v", goos, got, want)
		}
	}
}
