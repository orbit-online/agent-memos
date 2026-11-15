package store_test

import (
	"slices"
	"testing"

	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
)

func filter(t testing.TB, s string) ql.Filter {
	t.Helper()
	f, ds := ql.ParseFilter([]byte(s))
	if len(ds) > 0 {
		t.Fatalf("filter %s: %v", s, ds)
	}
	return f
}

func value(t testing.TB, name, v string) *ql.Value {
	return &filter(t, name+"="+v).Constraints[0].Value
}

func problemNames(ps []store.Problem) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Name)
	}
	slices.Sort(out)
	return out
}

func wantProblems(t *testing.T, set *store.Set, want ...string) {
	t.Helper()
	slices.Sort(want)
	if got := problemNames(set.Problems); !slices.Equal(got, want) {
		t.Errorf("problems %q, want %q", got, want)
		for _, p := range set.Problems {
			t.Log(p.Name + ": " + p.Detail())
		}
	}
}

func typed(name string, types ...string) *store.Store {
	s := &store.Store{Source: name + ".memo", Name: name, Version: store.Versions[0]}
	for i := 0; i+1 < len(types); i += 2 {
		s.Types = append(s.Types, store.Typing{Name: types[i], Type: types[i+1]})
	}
	return s
}

func TestLastClaimant(t *testing.T) {
	a, b := typed("a", "p", "string", "q", "number"), typed("b", "p", "number")
	set := store.Load([]*store.Store{a, b}, nil)
	wantProblems(t, set, store.PRetyped)
	if set.Types("p") != ql.Number || set.LastClaimant("p") != b {
		t.Errorf("p is %v from %v, want number from b", set.Types("p"), set.LastClaimant("p"))
	}
	if set.Types("q") != ql.Number || set.LastClaimant("q") != a {
		t.Errorf("q is %v, want number from a", set.Types("q"))
	}
	if set.Types("topic") != ql.String || set.LastClaimant("topic") != nil {
		t.Errorf("unclaimed topic is %v", set.Types("topic"))
	}
	if d := set.Problems[0].Detail(); d != "b: p is number, but string in a" {
		t.Errorf("retyped detail %q", d)
	}
}

func TestUnknownType(t *testing.T) {
	a := typed("a", "p", "number")
	a.NameDocs = []store.Documentation{{Name: "p", Text: "P"}}
	a.ValueDocs = []store.Documentation{{Name: "p", Value: value(t, "p", "1"), Text: "one"}}
	a.Static = []store.Static{{Attr: ql.Attr{Name: "p", Value: "1"}}}
	a.Memos = []*store.Memo{{Slug: "m", Instructions: "x",
		Filters: []ql.Filter{filter(t, "p=1"), filter(t, "topic=x")}, FilterLocs: []store.Loc{{Line: 1}, {Line: 2}}}}
	b := typed("b", "p", "numbr")
	set := store.Load([]*store.Store{a, b}, nil)
	wantProblems(t, set, store.PUnknownType, store.PRetyped)
	if !set.Omitted("p") || set.Omitted("topic") {
		t.Error("only p is omitted")
	}
	m := a.Memos[0]
	if len(m.Filters) != 1 || m.Filters[0].String() != "topic=x" || m.FilterLocs[0].Line != 2 {
		t.Errorf("filters %v at %v, want topic=x at 2", m.Filters, m.FilterLocs)
	}
	if _, ok := set.NameDoc("p"); ok || len(set.ValueDocs("p")) > 0 {
		t.Error("p's documentation is kept")
	}
	if inj := set.Inject(store.Caller{}); len(inj) > 0 {
		t.Errorf("injected %v", inj)
	}

	// An unknown type that a later store replaces omits nothing.
	set = store.Load([]*store.Store{typed("a", "p", "numbr"), typed("b", "p", "number")}, nil)
	wantProblems(t, set, store.PUnknownType, store.PRetyped)
	if set.Omitted("p") || set.Types("p") != ql.Number {
		t.Errorf("p is omitted or %v", set.Types("p"))
	}
}

func TestUntyped(t *testing.T) {
	a := typed("a", "p", "string", "@x", "number")
	a.NameDocs = []store.Documentation{{Name: "p", Text: "P"}, {Name: "q", Text: "Q"}, {Name: "@e", Text: "E"}}
	a.ValueDocs = []store.Documentation{{Name: "q", Value: value(t, "q", "1"), Text: "one"}}
	a.Static = []store.Static{{Attr: ql.Attr{Name: "p", Value: "1"}}, {Attr: ql.Attr{Name: "q", Value: "1"}}, {Attr: ql.Attr{Name: "@e", Value: "1"}}}
	set := store.Load([]*store.Store{a}, nil)
	// q's static value is untyped; documentation never is. The rules
	// cover nothing of an @ name (memo.md, Principle), so its type,
	// static value and documentation are dropped without a problem.
	wantProblems(t, set, store.PUntyped)
	if _, ok := set.NameDoc("@e"); ok {
		t.Error("@e's documentation is kept")
	}
	if _, ok := set.NameDoc("q"); !ok {
		t.Error("q's documentation is dropped")
	}
	if _, ok := set.ValueDoc("q", value(t, "q", "1").Items[0]); !ok {
		t.Error("q=1's documentation is dropped")
	}
	inj := set.Inject(store.Caller{})
	if len(inj) != 1 || inj[0].Attr != (ql.Attr{Name: "p", Value: "1"}) || inj[0].Store != "a" || !inj[0].Last {
		t.Errorf("injected %v, want p=1 from a", inj)
	}
}

func TestDocumentation(t *testing.T) {
	doc := func(name, text string) store.Documentation { return store.Documentation{Name: name, Text: text} }
	vdoc := func(name, v, text string) store.Documentation {
		return store.Documentation{Name: name, Value: value(t, name, v), Text: text}
	}
	// The documentation of a name is the last documenting store's.
	a, b, c := typed("a", "p", "string", "q", "string"), typed("b", "p", "string", "q", "string"), typed("c", "q", "string")
	a.NameDocs = []store.Documentation{doc("p", "first"), doc("q", "Q")}
	b.NameDocs = []store.Documentation{doc("p", "second"), doc("q", "Q")}
	a.ValueDocs = []store.Documentation{vdoc("p", "{x,y}", "X or Y"), vdoc("q", "x", "QX")}
	b.ValueDocs = []store.Documentation{vdoc("p", "y", "Y"), vdoc("p", "z", "Z")}
	set := store.Load([]*store.Store{a, b, c}, nil)
	wantProblems(t, set, store.PRedocumented, store.PRedocumented)
	if d, _ := set.NameDoc("p"); d.Text != "second" {
		t.Errorf("p is documented %q", d.Text)
	}
	if d, _ := set.NameDoc("q"); d.Text != "Q" {
		t.Errorf("q is documented %q", d.Text)
	}
	var got []string
	for _, d := range set.ValueDocs("p") {
		got = append(got, d.Value.String()+" "+d.Text)
	}
	if want := []string{"x X or Y", "y Y", "z Z"}; !slices.Equal(got, want) {
		t.Errorf("p's values %q, want %q", got, want)
	}
	if d, _ := set.ValueDoc("q", value(t, "q", "x").Items[0]); d.Text != "QX" {
		t.Errorf("q=x is documented %q", d.Text)
	}

	// A store that retypes a name drops the earlier documentation of it
	// and its values.
	a, b = typed("a", "p", "string"), typed("b", "p", "number")
	a.NameDocs = []store.Documentation{doc("p", "P")}
	a.ValueDocs = []store.Documentation{vdoc("p", "1", "one"), vdoc("p", "2", "two")}
	b.ValueDocs = []store.Documentation{vdoc("p", "1", "One")}
	set = store.Load([]*store.Store{a, b}, nil)
	wantProblems(t, set, store.PRetyped)
	if ds := set.ValueDocs("p"); len(ds) != 1 || ds[0].Text != "One" {
		t.Errorf("p's values %v, want only b's", ds)
	}
	if _, ok := set.NameDoc("p"); ok {
		t.Error("p keeps the documentation from before the retype")
	}

	// unfit-documentation (Linting): a value that isn't a valid = constraint value is kept.
	a = typed("a", "priority", "number")
	a.ValueDocs = []store.Documentation{vdoc("priority", "high", "H"), vdoc("priority", "*", "Any"), vdoc("priority", "3", "Three")}
	set = store.Load([]*store.Store{a}, nil)
	wantProblems(t, set)
	if ds := set.ValueDocs("priority"); len(ds) != 3 {
		t.Errorf("priority's values %v, want all three", ds)
	}
}

func TestFilterTypes(t *testing.T) {
	a := typed("a", "priority", "number")
	a.Memos = []*store.Memo{{Slug: "m", Instructions: "x", PragmasWhere: "m/pragmas",
		Filters:    []ql.Filter{filter(t, "priority=high"), filter(t, "priority>=3"), filter(t, "topic>=3")},
		FilterLocs: []store.Loc{{Line: 4, Col: 8, EndCol: 21}, {Line: 5, Col: 8, EndCol: 19}, {Line: 6}}}}
	set := store.Load([]*store.Store{a}, nil)
	wantProblems(t, set, store.PPragmas, store.PPragmas)
	if m := a.Memos[0]; len(m.Filters) != 1 || m.Filters[0].String() != "priority>=3" {
		t.Errorf("filters %v, want priority>=3", m.Filters)
	}
	if p := set.Problems[0]; p.Loc != (store.Loc{Line: 4, Col: 8, EndCol: 21}) || p.Where != "m/pragmas" {
		t.Errorf("problem at %s %v", p.Where, p.Loc)
	}
	if p := set.Problems[1]; p.Loc != (store.Loc{Line: 6}) {
		t.Errorf("problem at %v, want line 6", p.Loc)
	}
}

func TestVersion(t *testing.T) {
	for _, v := range []store.Version{{1, 0}, {1, 1}, {2, 0}, {0, 9}} {
		_, ok := store.CheckVersion(&store.Store{Version: v})
		if ok != slices.Contains(store.Versions, v) {
			t.Errorf("version %v supported %v", v, ok)
		}
	}
}

var typeTexts = []string{"string", "number", "version", "numbr"}

// The merged type of a name is its last claimant's, and every claimant
// that changes the type is retyped.
func TestMergeProperties(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		n := rapid.IntRange(1, 4).Draw(r, "stores")
		var stores []*store.Store
		last := map[string]string{}
		retyped := 0
		unknownType := 0
		for i := range n {
			s := typed(string(rune('a' + i)))
			for _, name := range rapid.SliceOfDistinct(rapid.SampledFrom([]string{"p", "q"}), rapid.ID[string]).Draw(r, "names") {
				tt := rapid.SampledFrom(typeTexts).Draw(r, "type")
				if prev, ok := last[name]; ok && prev != tt {
					retyped++
				}
				if tt == "numbr" {
					unknownType++
				}
				last[name] = tt
				s.Types = append(s.Types, store.Typing{Name: name, Type: tt})
			}
			stores = append(stores, s)
		}
		set := store.Load(stores, nil)
		for _, name := range []string{"p", "q"} {
			tt, claimed := last[name]
			switch {
			case !claimed:
				if set.Omitted(name) || set.Types(name) != ql.String {
					r.Fatalf("unclaimed %s is %v", name, set.Types(name))
				}
			case tt == "numbr":
				if !set.Omitted(name) {
					r.Fatalf("%s isn't omitted", name)
				}
			default:
				if set.Omitted(name) || set.Types(name).String() != tt {
					r.Fatalf("%s is %v, want %s", name, set.Types(name), tt)
				}
			}
		}
		got := problemNames(set.Problems)
		if c := countOf(got, store.PRetyped); c != retyped {
			r.Fatalf("%d retyped, want %d", c, retyped)
		}
		if c := countOf(got, store.PUnknownType); c != unknownType {
			r.Fatalf("%d unknown-type, want %d", c, unknownType)
		}
	})
}

func countOf(ss []string, s string) int {
	n := 0
	for _, x := range ss {
		if x == s {
			n++
		}
	}
	return n
}
