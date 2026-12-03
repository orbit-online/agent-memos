package ql

import "testing"

func TestResolveKeepsSpecialBytes(t *testing.T) {
	for _, c := range []struct{ dir, rel, abs string }{
		{"/a/b/c/d/e/f", "path=../../../../../../src/**", "path=/src/**"},
		{"/a/b", "path=../../?rc", "path=/?rc"},
		{"/a/b", `path=../../\*/*`, `path=/\*/*`},
		{"/a/b", "path={/y,../../x*}", "path={/y,/x*}"},
		{"/a/b", "path=../*", "path=/a/*"},
		{"/a/b", "path=x/*", "path=/a/b/x/*"},
	} {
		f, _ := ParseFilter([]byte(c.rel))
		f.Dir = c.dir
		want, _ := ParseFilter([]byte(c.abs))
		got := testEnv.Resolve(f).Constraints[0].Value
		for i, it := range want.Constraints[0].Value.Items {
			if !got.Items[i].Same(it) {
				t.Errorf("%s from %s: item %d is %q %v, want %q %v", c.rel, c.dir, i, got.Items[i].Bytes, got.Items[i].Special, it.Bytes, it.Special)
			}
		}
	}
}
