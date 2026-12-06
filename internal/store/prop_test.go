package store_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/internal/ql"
	"github.com/orbit-online/agent-memos/internal/store"
)

// Properties of models/merging.als.

var mergeNames = []string{"p", "q", "r"}

type merged struct {
	stores  []*store.Store
	written string
	call    ql.Call
	// By attribute name: the index of the last claimant (-1 for none),
	// its type text, its static values, and the call's written values
	// (nil when it passes none).
	last     map[string]int
	typeText map[string]string
	static   map[string][]string
	explicit map[string][]string
}

func (m merged) String() string {
	var b strings.Builder
	for _, s := range m.stores {
		fmt.Fprintf(&b, "%s: types %v static %v\n", s.Name, s.Types, s.Static)
	}
	fmt.Fprintf(&b, "call %q: %v", m.written, m.call.Notification.Attrs())
	return b.String()
}

// fits holds only for the values drawMerge draws.
func fits(typ, v string) bool {
	return typ != "number" || v != "x"
}

func drawnValue(r *rapid.T, f string) *ql.Value {
	g, ds := ql.ParseFilter([]byte(f))
	if len(ds) > 0 {
		r.Fatalf("filter %s: %v", f, ds)
	}
	return &g.Constraints[0].Value
}

func drawMerge(r *rapid.T) merged {
	m := merged{last: map[string]int{}, typeText: map[string]string{}, static: map[string][]string{}, explicit: map[string][]string{}}
	for _, n := range mergeNames {
		m.last[n] = -1
	}
	values := rapid.SampledFrom([]string{"1", "2", "x"})
	for i := range rapid.IntRange(1, 3).Draw(r, "stores") {
		s := typed(string(rune('a' + i)))
		for _, n := range rapid.SliceOfDistinct(rapid.SampledFrom(mergeNames), rapid.ID[string]).Draw(r, "typed") {
			tt := rapid.SampledFrom([]string{"string", "number", "numbr"}).Draw(r, "type")
			s.Types = append(s.Types, store.Typing{Name: n, Type: tt})
			m.last[n], m.typeText[n] = i, tt
			m.static[n] = nil
		}
		// Static values, also of names the store doesn't type (untyped).
		for range rapid.IntRange(0, 3).Draw(r, "static") {
			a := ql.Attr{Name: rapid.SampledFrom(mergeNames).Draw(r, "name"), Value: values.Draw(r, "value")}
			s.Static = append(s.Static, store.Static{Attr: a})
		}
		for _, a := range s.Static {
			if m.last[a.Name] == i {
				m.static[a.Name] = append(m.static[a.Name], a.Value)
			}
		}
		m.stores = append(m.stores, s)
	}
	var written []string
	for range rapid.IntRange(0, 4).Draw(r, "explicit") {
		n := rapid.SampledFrom(mergeNames).Draw(r, "name")
		// `NAME=` is malformed and passes NAME (Merging stores 4).
		v := rapid.SampledFrom([]string{"1", "2", "x", ""}).Draw(r, "value")
		written = append(written, n+"="+v)
		m.explicit[n] = append(m.explicit[n], v)
	}
	m.written = strings.Join(written, " ")
	set := store.Load(m.stores, nil)
	env := set.Env(ql.NewEnv(ql.DefaultTypes, "/home/u"))
	m.call = env.Read([]byte(m.written), set.Static(), nil)
	return m
}

// fitting is empty when n is omitted (type numbr).
func (m merged) fitting(n string, vs []string) []string {
	var out []string
	typ := "string"
	if m.last[n] >= 0 {
		typ = m.typeText[n]
	}
	for _, v := range vs {
		if typ != "numbr" && v != "" && fits(typ, v) && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	slices.Sort(out)
	return out
}

func (m merged) got(n string) []string {
	vs := slices.Clone(m.call.Notification.Values(n))
	slices.Sort(vs)
	return slices.Compact(vs)
}

// ownership and lastClaimantDecides: every attribute of a passed name is one
// the call passed, and every other is from the last claimant.
func TestOwnership(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		m := drawMerge(r)
		for _, n := range mergeNames {
			want := m.fitting(n, m.static[n])
			if m.explicit[n] != nil {
				want = m.fitting(n, m.explicit[n])
			}
			if got := m.got(n); !slices.Equal(got, want) {
				r.Fatalf("%s has %q, want %q\n%s", n, got, want, m)
			}
			if inj := m.call.InjectedNames[n]; inj != (m.explicit[n] == nil && len(m.got(n)) > 0) {
				r.Fatalf("%s injected %v\n%s", n, inj, m)
			}
		}
	})
}

func TestUnclaimedIsString(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		m := drawMerge(r)
		for _, n := range mergeNames {
			if m.last[n] >= 0 {
				continue
			}
			var want []string
			for _, v := range m.explicit[n] {
				if v != "" && !slices.Contains(want, v) {
					want = append(want, v)
				}
			}
			slices.Sort(want)
			if got := m.got(n); !slices.Equal(got, want) {
				r.Fatalf("unclaimed %s has %q, want %q\n%s", n, got, want, m)
			}
		}
	})
}

func TestEmptyValueRemoves(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		m := drawMerge(r)
		for _, n := range mergeNames {
			if m.explicit[n] != nil && !slices.ContainsFunc(m.explicit[n], func(v string) bool { return v != "" }) {
				if got := m.got(n); len(got) > 0 {
					r.Fatalf("%s= alone leaves %q\n%s", n, got, m)
				}
			}
		}
	})
}

// Also covers that the documentation of the name is from the last
// documenting store (Merging stores 5).
func TestRetypeIgnoresEarlier(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		var stores []*store.Store
		prev, retype, lastDoc := "", -1, -1
		for i := range rapid.IntRange(1, 4).Draw(r, "stores") {
			s := typed(fmt.Sprint(i))
			if rapid.Bool().Draw(r, "claims") {
				tt := rapid.SampledFrom([]string{"string", "number", "version"}).Draw(r, "type")
				s.Types = []store.Typing{{Name: "p", Type: tt}}
				if prev != "" && prev != tt {
					retype = i
				}
				prev = tt
			}
			for _, v := range rapid.SliceOfDistinct(rapid.SampledFrom([]string{"1", "2", "{1,2}", "{2,3}"}), rapid.ID[string]).Draw(r, "docs") {
				s.ValueDocs = append(s.ValueDocs, store.Documentation{Name: "p", Value: drawnValue(r, "p="+v), Text: s.Name})
			}
			if rapid.Bool().Draw(r, "documents p") {
				s.NameDocs = []store.Documentation{{Name: "p", Text: s.Name}}
				lastDoc = i
			}
			stores = append(stores, s)
		}
		set := store.Load(stores, nil)
		switch d, ok := set.NameDoc("p"); {
		case (lastDoc < 0 || lastDoc < retype) && ok:
			r.Fatalf("p keeps the documentation of store %s, none from the retype in %d on", d.Text, retype)
		case lastDoc >= 0 && lastDoc >= retype && (!ok || d.Text != fmt.Sprint(lastDoc)):
			r.Fatalf("p is documented by %q (%v), want store %d", d.Text, ok, lastDoc)
		}
		for _, d := range set.ValueDocs("p") {
			if i := int(d.Text[0] - '0'); i < retype {
				r.Fatalf("p=%s keeps the documentation of store %d, before the retype in %d", d.Value, i, retype)
			}
		}
	})
}

func TestBrokenValueDocsLinted(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		var stores []*store.Store
		for i := range rapid.IntRange(1, 3).Draw(r, "stores") {
			s := typed(fmt.Sprint(i), "p", rapid.SampledFrom([]string{"string", "number", "version"}).Draw(r, "type"))
			for _, v := range rapid.SliceOfDistinct(rapid.SampledFrom([]string{"1", "high", "*", "1*", "{1,high}", "{2,*}"}), rapid.ID[string]).Draw(r, "docs") {
				s.ValueDocs = append(s.ValueDocs, store.Documentation{Name: "p", Value: drawnValue(r, "p="+v), Text: v})
			}
			stores = append(stores, s)
		}
		set := store.Load(stores, nil)
		if slices.ContainsFunc(set.Problems, func(p store.Problem) bool { return p.Name != store.PRetyped && p.Name != store.PRedocumented }) {
			r.Fatalf("problems %v", set.Problems)
		}
		typ, unfit := set.Types("p"), 0
		for _, s := range stores {
			for _, d := range s.ValueDocs {
				if slices.ContainsFunc(d.Value.Items, func(it ql.Item) bool { return !ql.Fits(typ, it.Bytes) || it.IsGlob() && typ != ql.String }) {
					unfit++
				}
			}
		}
		got := 0
		for _, w := range set.Lint(set.Env(ql.Env{}), nil) {
			if w.Name == "unfit-documentation" {
				got++
			}
		}
		if got != unfit {
			r.Fatalf("p is %s: %d unfit-documentation warnings, want %d", typ, got, unfit)
		}
	})
}
