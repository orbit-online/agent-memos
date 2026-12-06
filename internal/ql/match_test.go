package ql

import (
	"runtime"
	"testing"
	"unicode/utf8"
)

// A transport judges the whole written attribute: 0xC3 is valid UTF-8
// only before a continuation byte.
func TestReadTransmits(t *testing.T) {
	call := testEnv.Read([]byte("topic=\xc3\xa9 activity=\xc3"), nil, utf8.ValidString)
	if got := call.Notification.Values("topic"); len(got) != 1 || got[0] != "\xc3\xa9" {
		t.Errorf("topic is %q, want [\"\\xc3\\xa9\"]", got)
	}
	if len(call.Malformed) != 1 || call.Malformed[0].Written != "activity=\xc3" || call.Malformed[0].Reason != Transport {
		t.Errorf("malformed %+v, want activity=\\xc3 for transport", call.Malformed)
	}
}

func TestReadHome(t *testing.T) {
	defer func() { Windows = runtime.GOOS == "windows" }()
	for _, c := range []struct {
		windows       bool
		found, read   string
		ok            bool
		src, expanded string
	}{
		{found: "/home/u", read: "/home/u", ok: true, src: "/home/u/src", expanded: "/home/u"},
		{found: "/home/u/", read: "/home/u", ok: true, src: "/home/u/src", expanded: "/home/u"},
		{found: "/home/u//", read: "/home/u", ok: true, src: "/home/u/src", expanded: "/home/u"},
		{found: "/", read: "/", ok: true, src: "/src", expanded: "/"},
		{found: "//", read: "//"},
		{found: "///", read: "///"},
		{found: "", read: ""},
		{found: "home/u/", read: "home/u"},
		{found: "C:/", read: "C:"}, // relative elsewhere
		{windows: true, found: `C:\`, read: "C:/", ok: true, src: "C:/src", expanded: "C:/"},
		{windows: true, found: `C:\Users\u\`, read: "C:/Users/u", ok: true, src: "C:/Users/u/src", expanded: "C:/Users/u"},
		{windows: true, found: `C:\\`, read: "C://"},
	} {
		Windows = c.windows
		read := readHome(c.found)
		if read != c.read || IsPathForm(read) != c.ok {
			t.Errorf("windows %v: home %q reads as %q (fits %v), want %q (fits %v)", c.windows, c.found, read, IsPathForm(read), c.read, c.ok)
		}
		if !c.ok {
			continue
		}
		if got := expandHome(read, "~/src"); got != c.src {
			t.Errorf("windows %v: with home %q, ~/src is %q, want %q", c.windows, c.found, got, c.src)
		}
		if got := expandHome(read, "~"); got != c.expanded {
			t.Errorf("windows %v: with home %q, ~ is %q, want %q", c.windows, c.found, got, c.expanded)
		}
	}
}

// The search for a witness tries the bytes of a range edge, here the drive
// letters of pathForm, which no glob names.
func TestOverlapsTriesDriveLetter(t *testing.T) {
	defer func() { Windows = runtime.GOOS == "windows" }()
	Windows = true
	f, _ := ParseFilter([]byte("path!=/**"))
	if ok, decided := testEnv.Compile(f).Overlaps(Notification{}); !ok || !decided {
		t.Errorf("path!=/** on Windows overlaps %v (decided %v), want true", ok, decided)
	}
}

// Under a root home ~/** is /**, its * still special.
func TestExpandKeepsSpecialBytes(t *testing.T) {
	f, _ := ParseFilter([]byte("path=~/**"))
	want, _ := ParseFilter([]byte("path=/**"))
	got := NewEnv(types, "/").expand(f.Constraints[0].Value.Items[0])
	if w := want.Constraints[0].Value.Items[0]; !got.Same(w) {
		t.Errorf("~/** under / is %q %v, want %q %v", got.Bytes, got.Special, w.Bytes, w.Special)
	}
}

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
