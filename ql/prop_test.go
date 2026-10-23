package ql

import (
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// Properties ported from models/query_language.als and
// models/written_form.als, over the generators in gen_test.go.

var env = testEnv

func TestItemRoundTrip(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		it := rapid.Custom(func(r *rapid.T) Item { return genValue(r, String, true) }).Draw(r, "item")
		got, ds := parseItem([]byte(it.String()), 0, len(it.String()))
		if len(ds) > 0 || !got.Same(it) {
			r.Fatalf("%q read back as %q %v (%v)", it.String(), got.Bytes, got.Special, ds)
		}
	})
}

func TestFilterRoundTrip(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		f := genFilter.Draw(r, "f")
		if len(f.Constraints) == 0 {
			return
		}
		got, ds := ParseFilter([]byte(f.String()))
		if len(ds) > 0 || len(got.Constraints) != len(f.Constraints) {
			r.Fatalf("%q: %v", f.String(), ds)
		}
		for i := range got.Constraints {
			if !got.Constraints[i].Same(f.Constraints[i]) {
				r.Fatalf("%q: constraint %d reads back as %q", f.String(), i, got.Constraints[i])
			}
		}
	})
}

func TestWrittenRoundTrip(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		a := Attr{genName.Draw(r, "name"), rapid.Custom(func(r *rapid.T) string { return genBytes(r, valByte, 1, 6, false).Bytes }).Draw(r, "v")}
		if types(a.Name) != String {
			a.Name = "a"
		}
		call := env.Read([]byte(a.String()), nil, nil)
		if got := call.Notification.Attrs(); len(got) != 1 || got[0] != a {
			r.Fatalf("%q read back as %v (%v)", a.String(), got, call.Malformed)
		}
	})
}

func singleValued(n Notification) []Notification {
	out := []Notification{{}}
	var names []string
	seen := map[string]bool{}
	for _, a := range n.Attrs() {
		if !seen[a.Name] {
			seen[a.Name] = true
			names = append(names, a.Name)
		}
	}
	for _, name := range names {
		var next []Notification
		for _, sv := range out {
			for _, v := range n.Values(name) {
				next = append(next, NewNotification(append(sv.Attrs(), Attr{name, v})...))
			}
		}
		out = next
	}
	return out
}

// Requirements 6.
func TestMonotonicity(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		f := genFilter.Draw(r, "f")
		m, n := env.Compile(f), genNear(r, f)
		more := NewNotification(append(n.Attrs(), genAttr.Draw(r, "a"))...)
		if m.Covers(n) && !m.Covers(more) {
			r.Fatal("adding an attribute removed a cover")
		}
	})
}

// Requirements 7, Covers 3.
func TestUnion(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		f := genFilter.Draw(r, "f")
		m, n := env.Compile(f), genNear(r, f)
		any := false
		for _, sv := range singleValued(n) {
			any = any || m.Covers(sv)
		}
		if any != m.Covers(n) {
			r.Fatalf("covers %v, single-valued notifications %v", m.Covers(n), any)
		}
	})
}

func TestCoversImpliesOverlaps(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		f := genFilter.Draw(r, "f")
		m, n := env.Compile(f), genNear(r, f)
		if m.Covers(n) && !m.Overlaps(n) {
			r.Fatal("covers without overlapping")
		}
	})
}

// Overlaps against its definition: a witness value completes the
// notification, and no short value is missed.
func TestOverlapsWitness(t *testing.T) {
	alpha := []byte("xy/.*?")
	var short []string
	var gen func(string)
	gen = func(p string) {
		if p != "" {
			short = append(short, p)
		}
		if len(p) < 3 {
			for _, c := range alpha {
				gen(p + string(c))
			}
		}
	}
	gen("")
	rapid.Check(t, func(r *rapid.T) {
		f := genFilter.Draw(r, "f")
		m := env.Compile(f)
		for _, name := range m.names {
			cs := m.cons[name]
			t := cs[0].t
			if t != String && t != Path {
				continue
			}
			w, ok, exact := regularWitness(cs, t)
			if !exact {
				continue
			}
			if ok && (!someSat(cs, []string{w}) || !Fits(t, w)) {
				r.Fatalf("%s: witness %q fails", f, w)
			}
			if !ok {
				for _, v := range short {
					if Fits(t, v) && someSat(cs, []string{v}) {
						r.Fatalf("%s: no witness, but %q satisfies %s", f, v, name)
					}
				}
			}
		}
	})
}

// Overlaps is covers when the notification has every constrained name.
func TestOverlapsIsCoversWhenComplete(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		f := genFilter.Draw(r, "f")
		n := genNear(r, f)
		for _, c := range f.Constraints {
			if n.Values(c.Name) == nil {
				return
			}
		}
		m := env.Compile(f)
		if m.Covers(n) != m.Overlaps(n) {
			r.Fatalf("covers %v, overlaps %v", m.Covers(n), m.Overlaps(n))
		}
	})
}

// Overlaps stays fast on globs whose complement explodes: exact on the
// = side, capped on the != side, where hitting the cap counts as
// satisfiable.
func TestOverlapsBounded(t *testing.T) {
	q := strings.Repeat("?", 30)
	for _, c := range []struct {
		filter string
		exact  bool
	}{
		{"a=*0" + q + "01", true},
		{"a!=*0" + q + "01", true}, // a short witness turns up at once
		// Can't be satisfied, so the whole product is searched, and the
		// complement of *0?…? has 2^30 states: the cap answers.
		{"a=*0" + q + " a!=*0" + q, false},
	} {
		f, ds := ParseFilter([]byte(c.filter))
		if len(ds) > 0 {
			t.Fatal(ds)
		}
		start := time.Now()
		m := testEnv.Compile(f)
		if !m.Overlaps(Notification{}) {
			t.Errorf("%s doesn't overlap", c.filter)
		}
		_, _, exact := regularWitness(m.cons["a"], String)
		if exact != c.exact {
			t.Errorf("%s: exact %v, want %v", c.filter, exact, c.exact)
		}
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%s took %s", c.filter, d)
		}
	}
}
