package store

import (
	"slices"
	"strconv"
	"strings"

	"github.com/orbit-online/agent-memos/internal/parse"
	"github.com/orbit-online/agent-memos/ql"
)

// claim is the last claimant of an attribute name (Merging stores 2).
type claim struct {
	store *Store
	typ   ql.Type
	ok    bool // false when the type is mistyped, which omits the name
}

// valueDoc is the merged documentation of one value.
type valueDoc struct {
	store *Store
	item  ql.Item
	doc   Documentation
}

// parseType reads a type of the query language.
func parseType(s string) (ql.Type, bool) {
	for t := ql.String; t <= ql.DateTime; t++ {
		if t.String() == s {
			return t, true
		}
	}
	return 0, false
}

func ext(name string) bool { return strings.HasPrefix(name, "@") }

// merge applies Typing, Documentation 5 and Merging stores to the loaded
// stores, then checks every filter against the merged types.
func (set *Set) merge() {
	set.claims = map[string]claim{}
	set.nameDocs = map[string]Documentation{}
	set.valDocs = map[string][]valueDoc{}
	p := func(name string, s *Store, where string, loc Loc, msg string) {
		set.problem(Problem{Name: name, Source: s.Source, Store: s.Label(), Where: where, Loc: loc, Msg: msg})
	}
	// both reports a problem of store b with an earlier store a, which
	// msg ends by naming.
	both := func(name string, a, b *Store, where string, loc Loc, msg string) {
		p(name, b, where, loc, msg+a.Label())
	}
	// Types and claims, in store order. retyped records the stores that
	// retype a name, which drop the earlier documentation of its values.
	typeText := map[string]string{}
	retyped := map[*Store]map[string]bool{}
	for _, s := range set.Stores {
		retyped[s] = map[string]bool{}
		s.Types = slices.DeleteFunc(s.Types, func(t Typing) bool {
			if ext(t.Name) {
				p(PProperty, s, t.Name, t.Loc, "a type for an extension's attribute name")
				return true
			}
			typ, ok := parseType(t.Type)
			if !ok {
				p(PMistyped, s, t.Name, t.Loc, t.Type+" isn't a type")
			}
			if prev, claimed := set.claims[t.Name]; claimed && typeText[t.Name] != t.Type {
				both(PRetyped, prev.store, s, t.Name, t.Loc, t.Name+" is "+t.Type+", but "+typeText[t.Name]+" in ")
				retyped[s][t.Name] = true
			}
			set.claims[t.Name] = claim{s, typ, ok}
			typeText[t.Name] = t.Type
			return false
		})
	}
	// Untyped and omitted parts of each store.
	for _, s := range set.Stores {
		s.NameDocs = slices.DeleteFunc(s.NameDocs, func(d Documentation) bool {
			switch {
			case set.Omitted(d.Name):
				return true
			case !ext(d.Name) && !typed(s, d.Name):
				p(PUntyped, s, d.Name, d.Loc, "documents "+d.Name+", which the store doesn't type")
				return true
			}
			return false
		})
		s.Static = slices.DeleteFunc(s.Static, func(a Static) bool {
			switch {
			case ext(a.Name) || set.Omitted(a.Name):
				return true
			case !typed(s, a.Name):
				p(PUntyped, s, a.Name, a.Loc, "a static value of "+a.Name+", which the store doesn't type")
				return true
			}
			return false
		})
		s.ValueDocs = slices.DeleteFunc(s.ValueDocs, func(d Documentation) bool {
			if set.Omitted(d.Name) {
				return true
			}
			f := ql.Filter{Constraints: []ql.Constraint{{Name: d.Name, Op: ql.Eq, Value: *d.Value}}}
			if ds := ql.Check(f, set.Types); len(ds) > 0 {
				p(PProperty, s, d.Name+"="+d.Value.String(), d.Loc, "documentation of a value: "+ds[0].Msg)
				return true
			}
			return false
		})
		for _, m := range s.Memos {
			set.checkFilters(s, m)
		}
	}
	// Documentation, in store order.
	for _, s := range set.Stores {
		for _, d := range s.NameDocs {
			if prev, ok := set.nameDocs[d.Name]; ok && prev.Text != d.Text {
				both(PRedocumented, set.docStore(prev), s, d.Name, d.Loc, "documents "+d.Name+" differently from ")
			}
			set.nameDocs[d.Name] = d
		}
		for n := range retyped[s] {
			delete(set.valDocs, n)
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
					both(PRedocumented, vds[i].store, s, d.Name+"="+it.String(), d.Loc, "documents "+d.Name+"="+it.String()+" differently from ")
				}
				vds[i] = valueDoc{s, it, one}
			}
		}
	}
	// The documentation of a claimed name is the last claimant's.
	for n, c := range set.claims {
		if d, ok := set.nameDocs[n]; ok && !slices.Contains(c.store.NameDocs, d) {
			delete(set.nameDocs, n)
		}
	}
}

// docStore returns the store a merged name documentation is from.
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

// DiagText is a query-language diagnostic as a problem's message.
func DiagText(d parse.Diag) string {
	return d.Msg + " at byte " + strconv.Itoa(d.Span.Start+1)
}

// Types gives the merged type of an attribute name: the last claimant's.
// An attribute name no store claims has memo's typing (ql.DefaultTypes)
// until stores type their attribute names.
func (set *Set) Types(name string) ql.Type {
	if c, ok := set.claims[name]; ok && c.ok {
		return c.typ
	}
	return ql.DefaultTypes(name)
}

// Omitted reports whether the last claimant of an attribute name has a
// mistyped type, which omits the name.
func (set *Set) Omitted(name string) bool {
	c, ok := set.claims[name]
	return ok && !c.ok
}

// LastClaimant returns the last claimant of an attribute name, or nil.
func (set *Set) LastClaimant(name string) *Store { return set.claims[name].store }

// Env returns env with the merged types and omitted names.
func (set *Set) Env(env ql.Env) ql.Env {
	env.Types, env.Omitted = set.Types, set.Omitted
	return env
}

// NameDoc returns the merged documentation of an attribute name.
func (set *Set) NameDoc(name string) (Documentation, bool) {
	d, ok := set.nameDocs[name]
	return d, ok
}

// ValueDocs returns the merged documentation of the values of an
// attribute name, one value each, in the order stores first document
// them.
func (set *Set) ValueDocs(name string) []Documentation {
	var out []Documentation
	for _, v := range set.valDocs[name] {
		out = append(out, v.doc)
	}
	return out
}

// ValueDoc returns the merged documentation of a value.
func (set *Set) ValueDoc(name string, it ql.Item) (Documentation, bool) {
	for _, v := range set.valDocs[name] {
		if v.item.Same(it) {
			return v.doc, true
		}
	}
	return Documentation{}, false
}
