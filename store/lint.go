package store

import (
	"maps"
	"slices"
	"strings"

	"github.com/orbit-online/agent-memos/ql"
)

// LintNames are the names of the warnings Lint returns.
var LintNames = []string{"no-filter", "empty", "dangling-reference", "empty-documentation", "unused-documentation",
	"undocumented", "older-than-import", "unused-injector", "version-release", "self-reference", "unfit-documentation",
	"unclaimed-documentation", "unsatisfiable", "overlaps", "unknown-lookup"}

// Lint returns likely mistakes in the loaded stores, as problems that
// omit nothing: Linting 1 to 10, `unclaimed-documentation`
// and three of memo's own, `unsatisfiable`
// (a filter that overlaps no notification), `overlaps` (a filter for which
// that can't be decided) and `unknown-lookup` (a lookup naming an
// attribute name no loaded filter constrains).
func (set *Set) Lint(env ql.Env) []Problem {
	var out []Problem
	warn := func(name string, s *Store, where string, loc Loc, msg string) {
		out = append(out, Problem{Name: name, Source: s.Source, Store: s.Label(), Where: where, Loc: loc, Msg: msg})
	}
	version := func(s *Store, where string, loc Loc, name, v string) {
		if set.Types(name) == ql.Version && !releaseDigits(v) {
			warn("version-release", s, where, loc, "a release component of version "+v+" doesn't start with a digit")
		}
	}
	// Documentation of a name that neither its store nor an earlier one
	// types: a later first claim with another type wouldn't clear it.
	claimed := map[string]bool{}
	for _, s := range set.Stores {
		for _, t := range s.Types {
			claimed[t.Name] = true
		}
		unclaimed := func(d Documentation, where string) {
			if !claimed[d.Name] && !strings.HasPrefix(d.Name, "@") {
				warn("unclaimed-documentation", s, where, d.Loc, "no store up to this one types "+d.Name)
			}
		}
		for _, d := range s.NameDocs {
			unclaimed(d, d.Name)
		}
		for _, d := range s.ValueDocs {
			unclaimed(d, d.Name+"="+d.Value.String())
		}
	}
	used := map[string]bool{} // attribute names
	var usedV []ql.Constraint // values, as constraints
	for _, s := range set.Stores {
		for _, d := range s.NameDocs {
			if d.Text == "" {
				warn("empty-documentation", s, d.Name, d.Loc, "the documentation is empty")
			}
		}
		for _, d := range s.ValueDocs {
			if d.Text == "" {
				warn("empty-documentation", s, d.Name+"="+d.Value.String(), d.Loc, "the documentation is empty")
			}
			f := ql.Filter{Constraints: []ql.Constraint{{Name: d.Name, Op: ql.Eq, Value: *d.Value}}}
			if ds := ql.Check(f, set.Types); len(ds) > 0 {
				warn("unfit-documentation", s, d.Name+"="+d.Value.String(), d.Loc, "as the value of an = constraint: "+ds[0].Msg)
			}
			for _, it := range d.Value.Items {
				version(s, d.Name+"="+d.Value.String(), d.Loc, d.Name, it.Bytes)
			}
		}
		for _, a := range s.Static {
			version(s, a.Name, a.Loc, a.Name, a.Value)
		}
		_, win := s.Injectors["windows"]
		_, unix := s.Injectors["unix"]
		if d, ok := s.Injectors["default"]; ok && win && unix {
			warn("unused-injector", s, "default", d.Loc, "windows and unix leave no operating system to default")
		}
		for _, im := range s.Imports {
			if t, ok := set.byName[im.Name]; ok && (s.Version.Major < t.Version.Major || s.Version.Major == t.Version.Major && s.Version.Minor < t.Version.Minor) {
				warn("older-than-import", s, "", im.Loc, "version "+s.Version.String()+" is older than "+im.Name+"'s "+t.Version.String())
			}
		}
		for _, m := range s.Memos {
			if len(m.Filters) == 0 {
				warn("no-filter", s, m.Slug, m.Loc, "the memo has no filter, so it never matches")
			}
			if !m.Disabled && m.Absent() {
				warn("empty", s, m.Slug, m.Loc, "the memo's instructions are empty, so it is absent")
			}
			for _, r := range append(slices.Clone(m.Before), m.After...) {
				switch e := set.Resolve(s, r); {
				case e == nil:
					warn("dangling-reference", s, m.Slug, r.Loc, r.String()+" resolves to no memo")
				case e.Memo == m:
					warn("self-reference", s, m.Slug, r.Loc, r.String()+" refers to the memo itself")
				}
			}
			for i, f := range m.Filters {
				ext := slices.ContainsFunc(f.Constraints, func(c ql.Constraint) bool { return strings.HasPrefix(c.Name, "@") })
				ok, decided := env.Compile(f).Overlaps(ql.Notification{})
				switch {
				case ext:
				case !decided:
					warn("overlaps", s, m.Slug, filterLoc(m, i), "can't decide whether filter "+f.String()+" can be satisfied")
				case !ok:
					warn("unsatisfiable", s, m.Slug, filterLoc(m, i), "filter "+f.String()+" can't be satisfied")
				}
				for _, c := range f.Constraints {
					used[c.Name] = true
					usedV = append(usedV, c)
					for _, it := range c.Value.Items {
						version(s, m.Slug, filterLoc(m, i), c.Name, it.Bytes)
					}
				}
			}
		}
	}
	// A store documents the names it types and their values for whoever
	// filters on them later (Linting 5).
	types := func(s *Store, n string) bool {
		return slices.ContainsFunc(s.Types, func(t Typing) bool { return t.Name == n })
	}
	for _, n := range slices.Sorted(maps.Keys(set.nameDocs)) {
		if d := set.nameDocs[n]; !used[n] && !types(set.docStore(d), n) {
			warn("unused-documentation", set.docStore(d), n, d.Loc, "no loaded filter uses it")
		}
	}
	for _, n := range slices.Sorted(maps.Keys(set.valDocs)) {
		for _, v := range set.valDocs[n] {
			if !types(v.store, n) && !slices.ContainsFunc(usedV, func(c ql.Constraint) bool {
				return c.Name == n && slices.ContainsFunc(c.Value.Items, v.item.Same)
			}) {
				warn("unused-documentation", v.store, n+"="+v.item.String(), v.doc.Loc, "no loaded filter uses it")
			}
		}
	}
	documented := map[string]bool{} // attribute names, once each
	var documentedV []ql.Constraint // values, once each
	for _, s := range set.Stores {
		for _, m := range s.Memos {
			for i, f := range m.Filters {
				for _, c := range f.Constraints {
					if _, ok := set.NameDoc(c.Name); !ok && !documented[c.Name] {
						warn("undocumented", s, m.Slug, filterLoc(m, i), "no loaded store documents "+c.Name)
						documented[c.Name] = true
					}
					for _, it := range c.Value.Items {
						if _, ok := set.ValueDoc(c.Name, it); !ok && !slices.ContainsFunc(documentedV, func(d ql.Constraint) bool {
							return d.Name == c.Name && d.Value.Items[0].Same(it)
						}) {
							warn("undocumented", s, m.Slug, filterLoc(m, i), "no loaded store documents "+c.Name+"="+it.String())
							documentedV = append(documentedV, ql.Constraint{Name: c.Name, Value: ql.Value{Items: []ql.Item{it}}})
						}
					}
				}
			}
			for _, l := range ql.FindLookups([]byte(m.Instructions)) {
				var names []string
				if l.Kind == ql.List && l.Arg != "" {
					names = []string{l.Arg}
				}
				if l.Kind == ql.Get {
					for _, a := range env.Read([]byte(l.Arg), nil, nil).Notification.Attrs() {
						names = append(names, a.Name)
					}
				}
				for _, n := range names {
					if !used[n] && !strings.HasPrefix(n, "@") {
						warn("unknown-lookup", s, m.Slug, instructionsLoc(m, l.Span.Start, l.Span.End),
							"no loaded filter constrains "+n)
					}
				}
			}
		}
	}
	return out
}

// releaseDigits reports whether every release component of a version
// value starts with a digit.
func releaseDigits(v string) bool {
	v, _, _ = strings.Cut(v, "+")
	v, _, _ = strings.Cut(v, "-")
	for _, c := range strings.Split(v, ".") {
		if c == "" || c[0] < '0' || c[0] > '9' {
			return false
		}
	}
	return true
}

func filterLoc(m *Memo, i int) Loc {
	if i < len(m.FilterLocs) {
		return m.FilterLocs[i]
	}
	return m.Loc
}

// instructionsLoc locates the bytes [start, end) of a memo's instructions,
// when they are on one line.
func instructionsLoc(m *Memo, start, end int) Loc {
	if m.InstructionsLine == 0 {
		return m.Loc
	}
	before := m.Instructions[:start]
	line := m.InstructionsLine + strings.Count(before, "\n")
	col := start - strings.LastIndex(before, "\n")
	if strings.Contains(m.Instructions[start:end], "\n") {
		return Loc{Line: line}
	}
	return Loc{Line: line, Col: col, EndCol: col + end - start}
}
