// Package output is what an implementation prints (spec/memo.md, Output):
// scopes, order, layout, reports and listings.
package output

import (
	"slices"
	"strings"

	"github.com/orbit-online/agent-memos/ql"
)

// Clause is one filter's constraints in a scope.
type Clause []ql.Constraint

// Scope is what a block applies to: clauses after absorption, in the order
// of the memo's filters. One empty clause is `general`.
type Scope []Clause

// expand expands each `=` set constraint into one clause per member.
func expand(c Clause) []Clause {
	out := []Clause{{}}
	for _, k := range c {
		if k.Op != ql.Eq || !k.Value.Set {
			for i := range out {
				out[i] = append(slices.Clone(out[i]), k)
			}
			continue
		}
		var next []Clause
		for _, o := range out {
			for _, m := range k.Value.Items {
				one := k
				one.Value = ql.Value{Items: []ql.Item{m}}
				next = append(next, append(slices.Clone(o), one))
			}
		}
		out = next
	}
	return out
}

func hasAll(c, d Clause) bool {
	for _, k := range d {
		if !slices.ContainsFunc(c, k.Same) {
			return false
		}
	}
	return true
}

// Narrower reports whether s is narrower than t (Scope 2): each expanded
// clause of s has all the constraints of some expanded clause of t.
func Narrower(s, t Scope) bool {
	var te []Clause
	for _, d := range t {
		te = append(te, expand(d)...)
	}
	for _, c := range s {
		for _, ce := range expand(c) {
			if !slices.ContainsFunc(te, func(d Clause) bool { return hasAll(ce, d) }) {
				return false
			}
		}
	}
	return true
}

// Same reports whether two scopes are the same: each narrower than the
// other.
func Same(s, t Scope) bool { return Narrower(s, t) && Narrower(t, s) }

// absorb drops each clause narrower than another; of two that are each
// narrower than the other, the later one.
func absorb(cs []Clause) Scope {
	var out Scope
	for i, c := range cs {
		dropped := false
		for j, d := range cs {
			if i != j && Narrower(Scope{c}, Scope{d}) && (!Narrower(Scope{d}, Scope{c}) || j < i) {
				dropped = true
				break
			}
		}
		if !dropped {
			out = append(out, c)
		}
	}
	return out
}

// scopeOf builds a memo's scope from the filters that cover the call's
// notification, without constraints on injected attribute names.
func scopeOf(covering []ql.Filter, unscoped map[string]bool) Scope {
	var cs []Clause
	for _, f := range covering {
		c := Clause{}
		for _, k := range f.Constraints {
			if !unscoped[k.Name] {
				c = append(c, k)
			}
		}
		cs = append(cs, c)
	}
	return absorb(cs)
}

// General reports whether the scope is written `general`.
func (s Scope) General() bool { return len(s) == 1 && len(s[0]) == 0 }

func (s Scope) String() string {
	if s.General() {
		return "general"
	}
	parts := make([]string, len(s))
	for i, c := range s {
		ks := make([]string, len(c))
		for j, k := range c {
			ks[j] = k.Written() // Scope 1: as written in the filter
		}
		parts[i] = strings.Join(ks, " ")
	}
	return strings.Join(parts, " | ")
}

// share orders the constraints within each clause by how many of the
// scopes have them, most first; ties keep their order (Scope 6).
func share(scopes []Scope) []Scope {
	count := func(k ql.Constraint) int {
		n := 0
		for _, s := range scopes {
			if slices.ContainsFunc(s, func(c Clause) bool { return slices.ContainsFunc(c, k.Same) }) {
				n++
			}
		}
		return n
	}
	out := make([]Scope, len(scopes))
	for i, s := range scopes {
		out[i] = make(Scope, len(s))
		for j, c := range s {
			c = slices.Clone(c)
			slices.SortStableFunc(c, func(a, b ql.Constraint) int { return count(b) - count(a) })
			out[i][j] = c
		}
	}
	return out
}
