package output

import (
	"fmt"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/ql"
)

// Properties ported from models/output.als, plus the ordering of
// Order 1 against random pragmas.

var env = ql.NewEnv(ql.DefaultTypes, "/home/u")

var genConstraint = rapid.Custom(func(r *rapid.T) ql.Constraint {
	text := rapid.SampledFrom([]string{"a=x", "a=y", "a={x,y}", "b=x", "b!=x", "a=x*", "b={x}"}).Draw(r, "c")
	f, ds := ql.ParseFilter([]byte(text))
	if len(ds) > 0 {
		panic(ds)
	}
	return f.Constraints[0]
})

var genClause = rapid.Custom(func(r *rapid.T) Clause {
	return Clause(rapid.SliceOfN(genConstraint, 0, 2).Draw(r, "clause"))
})

var genScope = rapid.Custom(func(r *rapid.T) Scope {
	return Scope(rapid.SliceOfN(genClause, 1, 3).Draw(r, "scope"))
})

var genNotification = rapid.Custom(func(r *rapid.T) ql.Notification {
	var as []ql.Attr
	for range rapid.IntRange(0, 3).Draw(r, "n") {
		as = append(as, ql.Attr{Name: rapid.SampledFrom([]string{"a", "b"}).Draw(r, "name"),
			Value: rapid.SampledFrom([]string{"x", "y", "xz"}).Draw(r, "value")})
	}
	return ql.NewNotification(as...)
})

// holds reports whether a scope applies to a notification: one of its
// clauses, read as a filter, covers it.
func holds(s Scope, n ql.Notification) bool {
	for _, c := range s {
		if env.Compile(ql.Filter{Constraints: c}).Covers(n) {
			return true
		}
	}
	return false
}

// narrowerIsSound: a narrower scope applies only where the broader one does.
func TestNarrowerIsSound(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		s, u := genScope.Draw(r, "s"), genScope.Draw(r, "t")
		n := genNotification.Draw(r, "n")
		if Narrower(s, u) && holds(s, n) && !holds(u, n) {
			r.Fatalf("%s is narrower than %s but holds alone for %v", s, u, n.Attrs())
		}
	})
}

func TestNarrowerIsTransitive(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		s, u, v := genScope.Draw(r, "s"), genScope.Draw(r, "t"), genScope.Draw(r, "u")
		if Narrower(s, u) && Narrower(u, v) && !Narrower(s, v) {
			r.Fatalf("%s < %s < %s, but not %s < %s", s, u, v, s, v)
		}
	})
}

func TestEverythingNarrowerThanGeneral(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		if s := genScope.Draw(r, "s"); !Narrower(s, Scope{{}}) {
			r.Fatalf("%s isn't narrower than general", s)
		}
	})
}

// absorptionKeepsMeaning: dropping absorbed clauses changes nothing a
// scope applies to.
func TestAbsorptionKeepsMeaning(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		s := genScope.Draw(r, "s")
		n := genNotification.Draw(r, "n")
		if holds(s, n) != holds(absorb(s), n) {
			r.Fatalf("%s absorbs to %s, which differs on %v", s, absorb(s), n.Attrs())
		}
	})
}

// Every before and after pragma between memos in the result orders their
// blocks, whatever the scopes, and every covered memo is printed once.
func TestOrderRespectsPragmas(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		n := rapid.IntRange(1, 6).Draw(r, "memos")
		type pair struct{ a, b int }
		var pairs []pair
		lines := make([][]string, n)
		for i := range n {
			lines[i] = append(lines[i], "filter="+rapid.SampledFrom([]string{"t=x", "t=y", "t=x u=v", "u=v"}).Draw(r, "f"))
		}
		// Every edge points forwards, so there are no cycles; either memo
		// may state it.
		for i := range n {
			for j := i + 1; j < n; j++ {
				if rapid.IntRange(0, 3).Draw(r, "edge") == 0 {
					pairs = append(pairs, pair{i, j})
					if rapid.Bool().Draw(r, "before") {
						lines[i] = append(lines[i], fmt.Sprintf("before=m%d", j))
					} else {
						lines[j] = append(lines[j], fmt.Sprintf("after=m%d", i))
					}
				}
			}
		}
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, "-- m%d/pragmas --\n%s\n-- m%d/instructions --\nM%d\n", i, strings.Join(lines[i], "\n"), i, i)
		}
		out := answerLookup(load([]string{b.String()}, env), env, "memo:get:t=x t=y u=v", nil)
		pos := map[int]int{}
		for i := range n {
			c := strings.Count(out, fmt.Sprintf("\nM%d\n", i))
			if c != 1 {
				r.Fatalf("M%d printed %d times:\n%s", i, c, out)
			}
			pos[i] = strings.Index(out, fmt.Sprintf("\nM%d\n", i))
		}
		for _, p := range pairs {
			if pos[p.a] > pos[p.b] {
				r.Fatalf("m%d should be before m%d:\n%s\n%s", p.a, p.b, b.String(), out)
			}
		}
	})
}
