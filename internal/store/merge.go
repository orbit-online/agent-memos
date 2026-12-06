package store

import (
	"slices"
	"strconv"
	"strings"

	"github.com/orbit-online/agent-memos/internal/parse"
	"github.com/orbit-online/agent-memos/internal/ql"
)

// claim is the last claimant of an attribute name (Merging stores 2).
type claim struct {
	store *Store
	typ   ql.Type
	ok    bool // false when the type is unknown-type, which omits the name
}

type valueDoc struct {
	store *Store
	item  ql.Item
	doc   Documentation
}

func parseType(s string) (ql.Type, bool) {
	for t := ql.String; t <= ql.DateTime; t++ {
		if t.String() == s {
			return t, true
		}
	}
	return 0, false
}

func ext(name string) bool { return strings.HasPrefix(name, "@") }

// merge applies Typing and Merging stores to the loaded stores, then
// checks every filter against the merged types.
func (set *Set) merge() {
	set.claims = map[string]claim{}
	set.nameDocs = map[string]Documentation{}
	set.valDocs = map[string][]valueDoc{}
	p := func(name string, s *Store, where string, loc Loc, msg string) {
		set.problem(Problem{Name: name, Source: s.Source, Store: s.Label(), Where: where, Loc: loc, Msg: msg})
	}
	both := func(name string, a, b *Store, where string, loc Loc, msg string) {
		p(name, b, where, loc, msg+a.Label())
	}
	typeText := map[string]string{}
	retyped := map[*Store]map[string]bool{}
	for _, s := range set.Stores {
		retyped[s] = map[string]bool{}
		s.Types = slices.DeleteFunc(s.Types, func(t Typing) bool {
			if ext(t.Name) {
				return true // not covered (memo.md, Principle)
			}
			typ, ok := parseType(t.Type)
			if !ok {
				p(PUnknownType, s, t.Name, t.Loc, t.Type+" isn't a type")
			}
			if prev, claimed := set.claims[t.Name]; claimed && typeText[t.Name] != t.Type {
				both(PRetyped, prev.store, s, "", t.Loc, t.Name+" is "+t.Type+", but "+typeText[t.Name]+" in ")
				retyped[s][t.Name] = true
			}
			set.claims[t.Name] = claim{s, typ, ok}
			typeText[t.Name] = t.Type
			return false
		})
	}
	for _, s := range set.Stores {
		// Documentation of an @ name isn't covered (memo.md, Principle).
		omitted := func(d Documentation) bool { return ext(d.Name) || set.Omitted(d.Name) }
		s.NameDocs = slices.DeleteFunc(s.NameDocs, omitted)
		s.ValueDocs = slices.DeleteFunc(s.ValueDocs, omitted)
		s.Static = slices.DeleteFunc(s.Static, func(a Static) bool {
			switch {
			case ext(a.Name) || set.Omitted(a.Name):
				return true
			case !typed(s, a.Name):
				p(PUntyped, s, "", a.Loc, "a static value of "+a.Name+", which the store doesn't type")
				return true
			}
			return false
		})
		for _, m := range s.Memos {
			set.checkFilters(s, m)
		}
	}
	for _, s := range set.Stores {
		for n := range retyped[s] {
			delete(set.nameDocs, n)
			delete(set.valDocs, n)
		}
		for _, d := range s.NameDocs {
			if prev, ok := set.nameDocs[d.Name]; ok && prev.Text != d.Text {
				both(PRedocumented, set.docStore(prev), s, "", d.Loc, "documents "+d.Name+" differently from ")
			}
			set.nameDocs[d.Name] = d
		}
		for _, d := range s.ValueDocs {
			for _, it := range d.Value.Items {
				one := d
				one.Value = &ql.Value{Items: []ql.Item{it}}
				vds := set.valDocs[d.Name]
				i := slices.IndexFunc(vds, func(v valueDoc) bool { return v.item.Same(it) })
				if i < 0 {
					set.valDocs[d.Name] = append(vds, valueDoc{s, it, one})
					continue
				}
				if vds[i].store != s && vds[i].doc.Text != d.Text {
					both(PRedocumented, vds[i].store, s, "", d.Loc, "documents "+d.Name+"="+it.String()+" differently from ")
				}
				vds[i] = valueDoc{s, it, one}
			}
		}
	}
}

func (set *Set) docStore(d Documentation) *Store {
	for _, s := range slices.Backward(set.Stores) {
		if slices.Contains(s.NameDocs, d) {
			return s
		}
	}
	return nil
}

// checkFilters omits the filters of a memo that constrain an omitted
// attribute name, and those with a problem under the merged types.
func (set *Set) checkFilters(s *Store, m *Memo) {
	var fs []ql.Filter
	var locs []Loc
	for i, f := range m.Filters {
		f.Dir = s.Dir
		loc := filterLoc(m, i)
		if slices.ContainsFunc(f.Constraints, func(c ql.Constraint) bool { return set.Omitted(c.Name) }) {
			continue
		}
		if ds := ql.Check(f, set.Types); len(ds) > 0 {
			set.problem(Problem{Name: PPragmas, Source: s.Source, Store: s.Label(), Where: m.PragmasWhere,
				Loc: diagLoc(loc, ds[0]), Msg: "filter: " + DiagText(ds[0])})
			continue
		}
		fs = append(fs, f)
		locs = append(locs, loc)
	}
	m.Filters, m.FilterLocs = fs, locs
}

// diagLoc narrows the location of a filter value to a diagnostic in it:
// at least one byte wide, but never past the value. A value without
// columns, such as a here-document, keeps its line.
func diagLoc(loc Loc, d parse.Diag) Loc {
	if loc.Col == 0 {
		return Loc{Line: loc.Line}
	}
	end := min(max(d.Span.End, d.Span.Start+1), loc.EndCol-loc.Col)
	return Loc{Line: loc.Line, Col: loc.Col + d.Span.Start, EndCol: loc.Col + max(end, d.Span.Start)}
}

func DiagText(d parse.Diag) string {
	return d.Msg + " at byte " + strconv.Itoa(d.Span.Start+1)
}

func (set *Set) Types(name string) ql.Type {
	if c, ok := set.claims[name]; ok && c.ok {
		return c.typ
	}
	return ql.String
}

func (set *Set) Omitted(name string) bool {
	c, ok := set.claims[name]
	return ok && !c.ok
}

func (set *Set) LastClaimant(name string) *Store { return set.claims[name].store }

func (set *Set) Env(env ql.Env) ql.Env {
	env.Types, env.Omitted = set.Types, set.Omitted
	return env
}

func (set *Set) NameDoc(name string) (Documentation, bool) {
	d, ok := set.nameDocs[name]
	return d, ok
}

// ValueDocs returns one documentation per value, in the order stores first
// document the values.
func (set *Set) ValueDocs(name string) []Documentation {
	var out []Documentation
	for _, v := range set.valDocs[name] {
		out = append(out, v.doc)
	}
	return out
}

func (set *Set) ValueDoc(name string, it ql.Item) (Documentation, bool) {
	for _, v := range set.valDocs[name] {
		if v.item.Same(it) {
			return v.doc, true
		}
	}
	return Documentation{}, false
}
