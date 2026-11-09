package store_test

import (
	"slices"
	"testing"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
)

// older-than-import, unused-injector, version-release, self-reference and
// unfit-documentation (Linting).
func TestLint(t *testing.T) {
	a := typed("a", "v", "version")
	a.Version = store.Version{Major: 1, Minor: 0}
	a.Imports = []store.Import{{Alias: "b", Name: "b"}}
	a.Injectors = map[string]store.Injector{"windows": {}, "unix": {}, "default": {}}
	a.Static = []store.Static{{Attr: ql.Attr{Name: "v", Value: "v1.2"}}}
	a.ValueDocs = []store.Documentation{{Name: "v", Value: value(t, "v", "{1.x,2-rc}"), Text: "V"}, {Name: "v", Value: value(t, "v", "1*"), Text: "Ones"}}
	a.Memos = []*store.Memo{{Slug: "m", Instructions: "x", Before: []store.Ref{{Slug: "m"}}, After: []store.Ref{{Alias: "b", Slug: "n"}},
		Filters: []ql.Filter{filter(t, "v>=5.latest+build v<6")}}}
	b := typed("b")
	b.Version = store.Version{Major: 1, Minor: 1}
	b.Memos = []*store.Memo{{Slug: "n", Instructions: "y", Filters: []ql.Filter{filter(t, "v=7")}}}
	set := store.Load([]*store.Store{a, b}, nil)
	var got []string
	for _, w := range set.Lint(set.Env(ql.Env{})) {
		if w.Name != "undocumented" && w.Name != "unused-documentation" {
			got = append(got, w.Name+": "+w.Detail())
		}
	}
	want := []string{
		"version-release: a v={1.x,2-rc}: a release component of version 1.x doesn't start with a digit",
		"unfit-documentation: a v=1*: as the value of an = constraint: glob in a version value",
		"version-release: a v: a release component of version v1.2 doesn't start with a digit",
		"unused-injector: a default: windows and unix leave no operating system to default",
		"older-than-import: a: version 1.0 is older than b's 1.1",
		"self-reference: a m: m refers to the memo itself",
		"version-release: a m: a release component of version 5.latest+build doesn't start with a digit",
	}
	if !slices.Equal(got, want) {
		t.Errorf("warnings\n%q\nwant\n%q", got, want)
	}
}

// unused-documentation (Linting): documentation of a name the documenting store types isn't
// unused, nor is that of its values.
func TestLintUnusedDocumentation(t *testing.T) {
	a := typed("a", "t", "string")
	a.NameDocs = []store.Documentation{{Name: "t", Text: "T"}}
	a.ValueDocs = []store.Documentation{{Name: "t", Value: value(t, "t", "x"), Text: "X"}}
	b := typed("b")
	b.NameDocs = []store.Documentation{{Name: "u", Text: "U"}}
	b.ValueDocs = []store.Documentation{{Name: "u", Value: value(t, "u", "y"), Text: "Y"}}
	set := store.Load([]*store.Store{a, b}, nil)
	var got []string
	for _, w := range set.Lint(set.Env(ql.Env{})) {
		if w.Name == "unused-documentation" {
			got = append(got, w.Detail())
		}
	}
	want := []string{"b u: no loaded filter uses it", "b u=y: no loaded filter uses it"}
	if !slices.Equal(got, want) {
		t.Errorf("warnings\n%q\nwant\n%q", got, want)
	}
}

// Documentation of a name that neither its store nor an earlier one
// types; `@` names have no type.
func TestLintUnclaimedDocumentation(t *testing.T) {
	a := typed("a")
	a.NameDocs = []store.Documentation{{Name: "n", Text: "N"}, {Name: "@x", Text: "X"}}
	b := typed("b", "n", "number")
	b.ValueDocs = []store.Documentation{{Name: "n", Value: value(t, "n", "1"), Text: "One"}}
	set := store.Load([]*store.Store{a, b}, nil)
	var got []string
	for _, w := range set.Lint(set.Env(ql.Env{})) {
		if w.Name == "unclaimed-documentation" {
			got = append(got, w.Detail())
		}
	}
	want := []string{"a n: no store up to this one types n"}
	if !slices.Equal(got, want) {
		t.Errorf("warnings\n%q\nwant\n%q", got, want)
	}
}
