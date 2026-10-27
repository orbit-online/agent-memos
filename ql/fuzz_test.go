package ql

import (
	"bytes"
	"testing"

	"github.com/orbit-online/agent-memos/internal/parse"
)

// Go native fuzzing, seeded from conformance/query-language.yaml.
// `go test -fuzz=FuzzX ./ql` runs one; CI runs each for a short budget.

func seedQL(f *testing.F, pick func(qlCase) *string) {
	f.Helper()
	for _, c := range loadCases[qlCase](f, "../conformance/query-language.yaml") {
		if s := pick(c); s != nil {
			f.Add([]byte(*s))
		}
	}
}

// A filter without problems prints as one that reads the same, and can
// be matched.
func FuzzParseFilter(f *testing.F) {
	seedQL(f, func(c qlCase) *string { return c.Filter })
	f.Fuzz(func(t *testing.T, src []byte) {
		fl, ds := ParseFilter(src)
		if len(ds) > 0 {
			return
		}
		again, ds := ParseFilter([]byte(fl.String()))
		if len(ds) > 0 || len(again.Constraints) != len(fl.Constraints) {
			t.Fatalf("%q prints as %q, which has problems %v", src, fl.String(), ds)
		}
		for i := range again.Constraints {
			if !again.Constraints[i].Same(fl.Constraints[i]) {
				t.Fatalf("%q prints as %q, constraint %d reads differently", src, fl.String(), i)
			}
		}
		if len(Check(fl, DefaultTypes)) == 0 {
			m := testEnv.Compile(fl)
			m.Covers(Notification{})
			if ok, decided := m.Overlaps(Notification{}); ok && !decided {
				t.Fatalf("%q overlaps undecided", src)
			}
		}
	})
}

// Every attribute a written notification reads to prints as a written
// attribute that reads back to it.
func FuzzRead(f *testing.F) {
	seedQL(f, func(c qlCase) *string { return c.Notification })
	f.Fuzz(func(t *testing.T, written []byte) {
		call := testEnv.Read(written, nil, nil)
		for _, a := range call.Notification.Attrs() {
			if types(a.Name) != String {
				continue // paths read back expanded, dates normalised
			}
			got := testEnv.Read([]byte(a.String()), nil, nil).Notification.Attrs()
			if len(got) != 1 || got[0] != a {
				t.Fatalf("%q: attribute %v prints as %q, which reads as %v", written, a, a.String(), got)
			}
		}
	})
}

// Every lookup found starts with `memo: and ends with a backtick.
func FuzzFindLookups(f *testing.F) {
	seedQL(f, func(c qlCase) *string { return c.Text })
	f.Fuzz(func(t *testing.T, text []byte) {
		for _, l := range FindLookups(text) {
			s := text[l.Span.Start:l.Span.End]
			if !bytes.HasPrefix(s, []byte("`memo:")) || s[len(s)-1] != '`' {
				t.Fatalf("%q: lookup at %v is %q", text, l.Span, s)
			}
		}
	})
}

func roundTrips(t *testing.T, tree func([]byte) *parse.Node, src []byte) {
	if n := tree(src); n.String() != string(src) || unread(n) {
		t.Fatalf("%q prints as %q, unread bytes %v", src, n.String(), unread(n))
	}
}

// The syntax trees of any filter, written notification or text print
// back as their input.
func FuzzFilterTree(f *testing.F) {
	seedQL(f, func(c qlCase) *string { return c.Filter })
	f.Fuzz(func(t *testing.T, src []byte) { roundTrips(t, FilterTree, src) })
}

func FuzzNotificationTree(f *testing.F) {
	seedQL(f, func(c qlCase) *string { return c.Notification })
	f.Fuzz(func(t *testing.T, src []byte) { roundTrips(t, NotificationTree, src) })
}

func FuzzTextTree(f *testing.F) {
	seedQL(f, func(c qlCase) *string { return c.Text })
	f.Fuzz(func(t *testing.T, src []byte) { roundTrips(t, TextTree, src) })
}
