package txtar

import (
	"strings"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
)

// Problem names this encoding adds.
const (
	PEncoding       = "encoding"
	PEntry          = "entry"
	PDuplicateEntry = "duplicate-entry"
)

var storeSections = map[string]bool{"store": true, "imports": true, "facets": true, "terms": true}
var memoSections = map[string]bool{"pragmas": true, "annotations": true, "instructions": true}

type decoder struct {
	s        *store.Store
	problems []store.Problem
	types    ql.Types
	order    []string // slugs, in memo order
}

func (d *decoder) problem(name, where string, line int, msg string) {
	d.problemAt(name, where, store.Loc{Line: line}, msg)
}

func (d *decoder) problemAt(name, where string, loc store.Loc, msg string) {
	d.problems = append(d.problems, store.Problem{Name: name, Source: d.s.Source, Where: where, Loc: loc, Msg: msg})
}

// Decode reads a store. source names the store while it has no name. The
// store is nil when it is omitted as a whole. Every problem is returned,
// with the store's label filled in.
func Decode(src []byte, source string, types ql.Types) (*store.Store, []store.Problem) {
	d := &decoder{s: &store.Store{Source: source}, types: types}
	s := d.decode(src)
	for i := range d.problems {
		d.problems[i].Store = d.s.Label()
	}
	return s, d.problems
}

func (d *decoder) decode(src []byte) *store.Store {
	if !ValidUTF8(src) {
		d.problem(PEncoding, "", 0, "not UTF-8")
		return nil
	}
	entries := d.entries(Split(src))
	st, ok := entries["store"]
	if !ok {
		d.problem(store.PVersion, "", 0, "no store section")
		return nil
	}
	d.s.Loc = store.Loc{Line: st.Line}
	if !d.storeSection(st) {
		return nil
	}
	if reject, ps := store.CheckVersions(d.s); len(ps) > 0 {
		d.problems = append(d.problems, ps...)
		if reject {
			return nil
		}
	}
	if e, ok := entries["imports"]; ok {
		d.imports(e)
	}
	if e, ok := entries["facets"]; ok {
		d.definitions(e, false)
	}
	if e, ok := entries["terms"]; ok {
		d.definitions(e, true)
	}
	d.memos(entries)
	return d.s
}

// entries checks entry names and returns the entries that name sections,
// by name, the last of each name. It records memo order in d.order.
func (d *decoder) entries(f File) map[string]*Entry {
	byName := map[string]*Entry{}
	var names []string
	for i := range f.Entries {
		e := &f.Entries[i]
		if _, dup := byName[e.Name]; dup {
			d.problem(PDuplicateEntry, e.Name, e.Line, "entry appears more than once")
		} else {
			names = append(names, e.Name)
		}
		byName[e.Name] = e
	}
	omit := map[string]bool{}
	author := func(name string) bool {
		for _, el := range strings.Split(name, "/") {
			if strings.HasPrefix(el, "@") {
				return true
			}
		}
		return false
	}
	for _, n := range names {
		e := byName[n]
		for _, el := range strings.Split(n, "/") {
			if el == "" || el == "." || el == ".." {
				d.problem(PEntry, n, e.Line, "empty, . or .. element")
				omit[n] = true
				break
			}
		}
	}
	for _, a := range names {
		for _, b := range names {
			if !strings.HasPrefix(b, a+"/") || omit[a] || omit[b] {
				continue
			}
			d.problem(PEntry, a, byName[a].Line, "entry "+a+" beside "+b)
			switch {
			case author(a) || author(b):
				omit[a], omit[b] = author(a), author(b)
			case storeSections[a]:
				omit[b] = true
			default:
				omit[a], omit[b] = true, true
			}
		}
	}
	out := map[string]*Entry{}
	for _, n := range names {
		e := byName[n]
		if omit[n] || author(n) {
			continue
		}
		els := strings.Split(n, "/")
		switch {
		case len(els) == 1 && storeSections[n]:
		case len(els) == 2 && memoSections[els[1]] && !storeSections[els[0]]:
			if strings.HasSuffix(els[0], " ") || strings.HasSuffix(els[0], "\t") {
				d.problem(PEntry, n, e.Line, "slug ends in white space")
				continue
			}
		default:
			d.problem(PEntry, n, e.Line, "names no section")
			continue
		}
		out[n] = e
	}
	// Memo order: the position of the instructions entry in use.
	for i := range f.Entries {
		e := &f.Entries[i]
		if slug, ok := strings.CutSuffix(e.Name, "/instructions"); ok && out[e.Name] == e {
			d.order = append(d.order, slug)
		}
	}
	return out
}
