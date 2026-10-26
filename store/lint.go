package store

import (
	"slices"
	"strings"

	"github.com/orbit-online/agent-memos/ql"
)

// Lint returns likely mistakes in the loaded stores, as problems that
// omit nothing: Linting 1 to 6, and three of memo's own, `unsatisfiable`
// (a filter that overlaps no notification), `overlaps` (a filter for which
// that can't be decided) and `unknown-lookup` (a lookup naming an
// attribute name no loaded filter constrains).
func (set *Set) Lint(env ql.Env) []Problem {
	var out []Problem
	warn := func(name string, s *Store, where string, loc Loc, msg string) {
		out = append(out, Problem{Name: name, Source: s.Source, Store: s.Label(), Where: where, Loc: loc, Msg: msg})
	}
	defined := map[string]bool{} // attribute names
	var definedV []Definition    // values
	used := map[string]bool{}    // attribute names
	var usedV []ql.Constraint    // values, as constraints
	for _, s := range set.Stores {
		for _, d := range s.Facets {
			defined[d.Name] = true
			if d.Text == "" {
				warn("empty-definition", s, d.Name, d.Loc, "the definition is empty")
			}
		}
		for _, d := range s.Terms {
			definedV = append(definedV, d)
			if d.Text == "" {
				warn("empty-definition", s, d.Name+"="+d.Value.String(), d.Loc, "the definition is empty")
			}
		}
		for _, im := range s.Imports {
			if t, ok := set.byName[im.Name]; ok && (s.Memo.Major < t.Memo.Major || s.Memo.Major == t.Memo.Major && s.Memo.Minor < t.Memo.Minor) {
				warn("older-than-import", s, "", im.Loc, "memo version "+s.Memo.String()+" is older than "+im.Name+"'s "+t.Memo.String())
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
				if set.Resolve(s, r) == nil {
					warn("dangling-reference", s, m.Slug, r.Loc, r.String()+" resolves to no memo")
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
				}
			}
		}
	}
	for _, s := range set.Stores {
		for _, d := range s.Facets {
			if !used[d.Name] {
				warn("unused-definition", s, d.Name, d.Loc, "no loaded filter uses it")
			}
		}
		for _, d := range s.Terms {
			if !slices.ContainsFunc(usedV, func(c ql.Constraint) bool {
				return c.Name == d.Name && slices.ContainsFunc(c.Value.Items, func(it ql.Item) bool {
					return slices.ContainsFunc(d.Value.Items, it.Same)
				})
			}) {
				warn("unused-definition", s, d.Name+"="+d.Value.String(), d.Loc, "no loaded filter uses it")
			}
		}
		for _, m := range s.Memos {
			for i, f := range m.Filters {
				for _, c := range f.Constraints {
					if !defined[c.Name] {
						warn("undefined", s, m.Slug, filterLoc(m, i), "no loaded store defines "+c.Name)
						defined[c.Name] = true // once per name
					}
					for _, it := range c.Value.Items {
						if !slices.ContainsFunc(definedV, func(d Definition) bool {
							return d.Name == c.Name && slices.ContainsFunc(d.Value.Items, it.Same)
						}) {
							warn("undefined", s, m.Slug, filterLoc(m, i), "no loaded store defines "+c.Name+"="+it.String())
							definedV = append(definedV, Definition{Name: c.Name, Value: &ql.Value{Items: []ql.Item{it}}})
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
