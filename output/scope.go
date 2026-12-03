// Package output writes answers (spec/memo.md, Output).
package output

import (
	"slices"
	"strings"

	"github.com/orbit-online/agent-memos/ql"
)

type Clause []ql.Constraint

// Scope keeps the clauses in the order of the memo filters. One empty
// clause is `general`.
type Scope []Clause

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

// Narrower is Scope 2.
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

func Same(s, t Scope) bool { return Narrower(s, t) && Narrower(t, s) }

// Of two clauses each narrower than the other, absorb drops the later one.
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

func (s Scope) General() bool { return len(s) == 1 && len(s[0]) == 0 }

func (s Scope) String() string {
	if s.General() {
		return "general"
	}
	parts := make([]string, len(s))
	for i, c := range s {
		ks := make([]string, len(c))
		for j, k := range c {
			ks[j] = k.Written() // Scope 1
		}
		parts[i] = strings.Join(ks, " ")
	}
	return strings.Join(parts, " | ")
}

// share is Scope 6.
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
