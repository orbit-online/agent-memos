package output

import (
	"fmt"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
)

// Stores built directly, for what the txtar encoding in use can't write
// yet: types and documentation from several stores.

func mustFilter(t interface{ Fatalf(string, ...any) }, s string) ql.Filter {
	f, ds := ql.ParseFilter([]byte(s))
	if len(ds) > 0 {
		t.Fatalf("filter %s: %v", s, ds)
	}
	return f
}

func memoStore(name string, filters ...ql.Filter) *store.Store {
	s := &store.Store{Source: name + ".memo", Name: name, Version: store.Versions[0]}
	if len(filters) > 0 {
		s.Memos = []*store.Memo{{Slug: "m", Instructions: "x", Filters: filters, FilterLocs: make([]store.Loc, len(filters))}}
	}
	return s
}

func listAnswer(set *store.Set, name string) string {
	e := set.Env(env)
	return string(List(Call{Set: set, Env: e, Read: e.Read(nil, nil, nil)}, name))
}

// memo#listings/2: list N on an omitted name has only its report lines.
func TestListOmittedName(t *testing.T) {
	a := memoStore("a", mustFilter(t, "p=1"), mustFilter(t, "topic=x"))
	a.Types = []store.Typing{{Name: "p", Type: "number"}}
	b := memoStore("b")
	b.Types = []store.Typing{{Name: "p", Type: "numbr"}}
	got := listAnswer(store.Load([]*store.Store{a, b}, nil), "p")
	if !strings.Contains(got, "BROKEN: unknown-type: ") || strings.Contains(got, "\n\n") {
		t.Errorf("answer:\n%s", got)
	}
}

// memo#listings/4: the type tag is the merged type, the last claimant's.
func TestListMergedType(t *testing.T) {
	a := memoStore("a", mustFilter(t, "p=1"))
	a.Types = []store.Typing{{Name: "p", Type: "number"}}
	a.NameDocs = []store.Documentation{{Name: "p", Text: "P from a"}}
	b := memoStore("b")
	b.Types = []store.Typing{{Name: "p", Type: "version"}}
	got := listAnswer(store.Load([]*store.Store{a, b}, nil), "p")
	if !strings.HasSuffix(got, "\n\np # [type=version]\np=1\n") {
		t.Errorf("answer:\n%s", got)
	}
}

// memo#listings/5: every value line carries the documentation of the
// last store that documents a value reading the same, on that line
// only, and none when it is empty.
func TestListValueDocsMerged(t *testing.T) {
	values := []string{"a", "b", "c"}
	rapid.Check(t, func(r *rapid.T) {
		n := rapid.IntRange(1, 4).Draw(r, "stores")
		last := map[string]string{}
		var stores []*store.Store
		for i := range n {
			s := memoStore(fmt.Sprintf("s%d", i))
			if i == n-1 {
				s = memoStore(s.Name, mustFilter(r, "topic={a,b,c}"))
			}
			for _, v := range values {
				if !rapid.Bool().Draw(r, "documents") {
					continue
				}
				text := rapid.SampledFrom([]string{"", "one", "two", "[x"}).Draw(r, "text")
				// A set of one member reads the same as the value.
				spelled := rapid.SampledFrom([]string{v, "{" + v + "}"}).Draw(r, "spelled")
				s.ValueDocs = append(s.ValueDocs, store.Documentation{Name: "topic", Value: &mustFilter(r, "topic="+spelled).Constraints[0].Value, Text: text})
				last[v] = text
			}
			stores = append(stores, s)
		}
		got := listAnswer(store.Load(stores, nil), "topic")
		_, body, _ := strings.Cut(got, "\n\n")
		want := "topic\n"
		for _, v := range values {
			want += "topic=" + v
			switch d := last[v]; {
			case strings.HasPrefix(d, "["):
				want += ` # \` + d
			case d != "":
				want += " # " + d
			}
			want += "\n"
		}
		if body != want {
			r.Fatalf("answer:\n%s\nwant listing:\n%s", got, want)
		}
	})
}

// memo#absent-memos, memo#path: a `~` filter of an absent memo raises
// `home` like one of a present memo.
func TestAbsentTildeFilterRaisesHome(t *testing.T) {
	for _, disabled := range []bool{true, false} {
		a := memoStore("a", mustFilter(t, "topic=a"))
		a.Types = []store.Typing{{Name: "path", Type: "path"}}
		m := &store.Memo{Slug: "n", Filters: []ql.Filter{mustFilter(t, "path=~/x")}, FilterLocs: make([]store.Loc, 1), Disabled: disabled}
		if disabled {
			m.Instructions = "x"
		}
		a.Memos = append(a.Memos, m)
		set := store.Load([]*store.Store{a}, nil)
		e := set.Env(ql.NewEnv(ql.DefaultTypes, ""))
		got := string(Get(Call{Set: set, Env: e, Read: e.Read(nil, nil, nil)}))
		if !strings.HasPrefix(got, "BROKEN: home: ") {
			t.Errorf("disabled=%v: answer:\n%s", disabled, got)
		}
	}
}
