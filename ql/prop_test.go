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

// overlaps is Overlaps where the test doesn't care whether it decided.
func overlaps(m Matcher, n Notification) bool {
	ok, _ := m.Overlaps(n)
	return ok
}

func TestCoversImpliesOverlaps(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		f := genFilter.Draw(r, "f")
		m, n := env.Compile(f), genNear(r, f)
		if m.Covers(n) && !overlaps(m, n) {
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
		if ok, decided := m.Overlaps(n); m.Covers(n) != ok || !decided {
			r.Fatalf("covers %v, overlaps %v (decided %v)", m.Covers(n), ok, decided)
		}
	})
}

// Overlaps stays fast on globs whose complement explodes: exact on the
// = side, capped on the != side, where hitting the cap leaves it
// undecided.
func TestOverlapsBounded(t *testing.T) {
	q := strings.Repeat("?", 30)
	for _, c := range []struct {
		filter            string
		overlaps, decided bool
	}{
		{"a=*0" + q + "01", true, true},
		{"a!=*0" + q + "01", true, true}, // a short witness turns up at once
		// The = item reads the same as the != item: decided before the
		// search.
		{"a=*0" + q + " a!=*0" + q, false, true},
		// Can't be satisfied, so the whole product is searched, and the
		// complement of *0?…? has 2^31 states: the search gives up.
		{"a=*0" + q + "x a!=*0" + q + "?", false, false},
	} {
		f, ds := ParseFilter([]byte(c.filter))
		if len(ds) > 0 {
			t.Fatal(ds)
		}
		start := time.Now()
		ok, decided := testEnv.Compile(f).Overlaps(Notification{})
		if ok != c.overlaps || decided != c.decided {
			t.Errorf("%s: overlaps %v, decided %v; want %v, %v", c.filter, ok, decided, c.overlaps, c.decided)
		}
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%s took %s", c.filter, d)
		}
	}
}

// The version order is a total preorder: comparing is antisymmetric and
// transitive, and build metadata never counts.
func TestVersionOrder(t *testing.T) {
	sign := func(x int) int { return min(max(x, -1), 1) }
	rapid.Check(t, func(r *rapid.T) {
		a, b, c := genVersion(r), genVersion(r), genVersion(r)
		if sign(compareVersion(a, b)) != -sign(compareVersion(b, a)) {
			r.Fatalf("%q and %q compare both ways", a, b)
		}
		if compareVersion(a, b) <= 0 && compareVersion(b, c) <= 0 && compareVersion(a, c) > 0 {
			r.Fatalf("%q <= %q <= %q, but %q > %q", a, b, c, a, c)
		}
		if base, _, _ := strings.Cut(a, "+"); compareVersion(a, base+"+"+b) != 0 {
			r.Fatalf("%q and %q differ by build metadata only", a, base+"+"+b)
		}
	})
}

// neighbours returns values of type t at and around v: for a version,
// components and pre-releases added, for a number, a step either way.
func neighbours(t Type, v string) []string {
	if t == Number {
		x, _ := parseNumber(v)
		var out []string
		for _, d := range []string{"0", "0.5", "1", "-0.5", "-1", "0.01", "-0.01"} {
			y, _ := parseNumber(strings.TrimPrefix(d, "-"))
			if strings.HasPrefix(d, "-") {
				y.Neg(y)
			}
			out = append(out, y.Add(y, x).FloatString(3))
		}
		return out
	}
	base, _, _ := strings.Cut(v, "+")
	rel, _, _ := strings.Cut(base, "-")
	return []string{v, base + ".", base + "..", base + ".0", base + ".1", base + "-", base + "-.", rel + ".", rel + ".0.1", rel + "-a", base + "a", base + "1"}
}

// Overlaps on number and version names the notification lacks: a filter
// that doesn't overlap has no value among the neighbours of its values
// and random ones that satisfies it.
func TestOrderedWitness(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		f := genFilter.Draw(r, "f")
		m := env.Compile(f)
		for _, name := range m.names {
			cs := m.cons[name]
			t := cs[0].t
			if t != Number && t != Version {
				continue
			}
			if orderedSatisfiable(cs, t) {
				continue
			}
			var pool []string
			for _, c := range cs {
				for _, it := range c.items {
					pool = append(pool, neighbours(t, it.Bytes)...)
				}
				if c.op.Ordering() {
					pool = append(pool, neighbours(t, c.ord)...)
				}
			}
			for range 10 {
				pool = append(pool, genValue(r, t, false).Bytes)
			}
			for _, v := range pool {
				if Fits(t, v) && someSat(cs, []string{v}) {
					r.Fatalf("%s: unsatisfiable, but %q satisfies %s", f, v, name)
				}
			}
		}
	})
}
