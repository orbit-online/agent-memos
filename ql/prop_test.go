package ql

import (
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// Properties ported from models/query_language.als and
// models/written_form.als. Names and values come from small alphabets so
// collisions, and therefore matches, are common.

var genName = rapid.SampledFrom([]string{"a", "b", "path"})

func genItem(t Type) *rapid.Generator[Item] {
	return rapid.Custom(func(r *rapid.T) Item {
		var b strings.Builder
		var special []bool
		if t == Path {
			b.WriteByte('/')
			special = append(special, false)
		}
		for range rapid.IntRange(0, 4).Draw(r, "len") {
			c := rapid.SampledFrom([]byte("xy/.*?\\ ,{")).Draw(r, "c")
			s := (c == '*' || c == '?') && rapid.Bool().Draw(r, "special")
			b.WriteByte(c)
			special = append(special, s)
		}
		if b.Len() == 0 {
			b.WriteByte('x')
			special = append(special, false)
		}
		it := Item{Bytes: b.String(), Special: special}
		if !it.IsGlob() {
			it.Special = nil
		}
		return it
	})
}

var genFilter = rapid.Custom(func(r *rapid.T) Filter {
	var f Filter
	for range rapid.IntRange(1, 3).Draw(r, "n") {
		name := genName.Draw(r, "name")
		t := DefaultTypes(name)
		c := Constraint{Name: name, Op: rapid.SampledFrom([]Op{Eq, Ne}).Draw(r, "op")}
		if rapid.Bool().Draw(r, "set") {
			c.Value = Value{Set: true, Items: rapid.SliceOfN(genItem(t), 0, 2).Draw(r, "items")}
		} else {
			c.Value = Value{Items: []Item{genItem(t).Draw(r, "item")}}
		}
		if len(Check(Filter{[]Constraint{c}}, DefaultTypes)) == 0 {
			f.Constraints = append(f.Constraints, c)
		}
	}
	return f
})

var genAttr = rapid.Custom(func(r *rapid.T) Attr {
	name := genName.Draw(r, "name")
	if name == "path" {
		v := "/" + rapid.SampledFrom([]string{"", "x", "y", "x/y", "x/x"}).Draw(r, "path")
		return Attr{name, v}
	}
	return Attr{name, rapid.StringOfN(rapid.SampledFrom([]rune("xy/.*")), 1, 3, -1).Draw(r, "v")}
})

var genNotification = rapid.Custom(func(r *rapid.T) Notification {
	return NewNotification(rapid.SliceOfN(genAttr, 0, 4).Draw(r, "attrs")...)
})

var env = NewEnv(DefaultTypes, "/home/u")

func TestItemRoundTrip(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		it := genItem(String).Draw(r, "item")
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
		a := Attr{"a", rapid.StringOfN(rapid.SampledFrom([]rune("x= *?`{},[]\\\t!<>")), 1, 5, -1).Draw(r, "v")}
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
		m := env.Compile(genFilter.Draw(r, "f"))
		n := genNotification.Draw(r, "n")
		more := NewNotification(append(n.Attrs(), genAttr.Draw(r, "a"))...)
		if m.Covers(n) && !m.Covers(more) {
			r.Fatal("adding an attribute removed a cover")
		}
	})
}

// Requirements 7, Covers 3.
func TestUnion(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		m := env.Compile(genFilter.Draw(r, "f"))
		n := genNotification.Draw(r, "n")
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
		m := env.Compile(genFilter.Draw(r, "f"))
		n := genNotification.Draw(r, "n")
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
			w, ok := regularWitness(cs, t)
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
		n := genNotification.Draw(r, "n")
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
