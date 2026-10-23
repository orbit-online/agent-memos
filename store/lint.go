package store

import (
	"slices"

	"github.com/orbit-online/agent-memos/ql"
)

// Lint returns the likely mistakes of Linting 1 to 6 in the loaded stores,
// as problems that omit nothing.
func (set *Set) Lint() []Problem {
	var out []Problem
	warn := func(name string, s *Store, where, msg string) {
		out = append(out, Problem{Name: name, Store: s.Label(), Where: where, Msg: msg})
	}
	defined := map[string]bool{}  // attribute names
	definedV := []Definition{}    // values
	used := map[string]bool{}     // attribute names
	usedV := []ql.Constraint{}    // values, as constraints
	for _, s := range set.Stores {
		for _, d := range s.Facets {
			defined[d.Name] = true
			if d.Text == "" {
				warn("empty-definition", s, d.Name, "the definition is empty")
			}
		}
		for _, d := range s.Terms {
			definedV = append(definedV, d)
			if d.Text == "" {
				warn("empty-definition", s, d.Name+"="+d.Value.String(), "the definition is empty")
			}
		}
		for _, im := range s.Imports {
			if t, ok := set.byName[im.Name]; ok && (s.Memo.Major < t.Memo.Major || s.Memo.Major == t.Memo.Major && s.Memo.Minor < t.Memo.Minor) {
				warn("older-than-import", s, "", "memo version "+s.Memo.String()+" is older than "+im.Name+"'s "+t.Memo.String())
			}
		}
		for _, m := range s.Memos {
			if len(m.Filters) == 0 {
				warn("no-filter", s, m.Slug, "the memo has no filter, so it never matches")
			}
			if !m.Disabled && m.Absent() {
				warn("empty", s, m.Slug, "the memo's instructions are empty, so it is absent")
			}
			for _, r := range append(slices.Clone(m.Before), m.After...) {
				if set.Resolve(s, r) == nil {
					warn("dangling-reference", s, m.Slug, r.String()+" resolves to no memo")
				}
			}
			for _, f := range m.Filters {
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
				warn("unused-definition", s, d.Name, "no loaded filter uses it")
			}
		}
		for _, d := range s.Terms {
			if !slices.ContainsFunc(usedV, func(c ql.Constraint) bool {
				return c.Name == d.Name && slices.ContainsFunc(c.Value.Items, func(it ql.Item) bool {
					return slices.ContainsFunc(d.Value.Items, it.Same)
				})
			}) {
				warn("unused-definition", s, d.Name+"="+d.Value.String(), "no loaded filter uses it")
			}
		}
		for _, m := range s.Memos {
			for _, f := range m.Filters {
				for _, c := range f.Constraints {
					if !defined[c.Name] {
						warn("undefined", s, m.Slug, "no loaded store defines "+c.Name)
						defined[c.Name] = true // once per name
					}
					for _, it := range c.Value.Items {
						if !slices.ContainsFunc(definedV, func(d Definition) bool {
							return d.Name == c.Name && slices.ContainsFunc(d.Value.Items, it.Same)
						}) {
							warn("undefined", s, m.Slug, "no loaded store defines "+c.Name+"="+it.String())
							definedV = append(definedV, Definition{Name: c.Name, Value: &ql.Value{Items: []ql.Item{it}}})
						}
					}
				}
			}
		}
	}
	return out
}
