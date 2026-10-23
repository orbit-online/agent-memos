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

// Scopes need constraints that collide to be narrower than each other,
// so names come from a, b and any name, values from bytes x, y, a glob
// byte and any other byte.
var (
	genName  = rapid.OneOf(rapid.SampledFrom([]string{"a", "b"}), rapid.StringOfN(rapid.RuneFrom([]rune("abc_.-")), 1, 2, -1))
	genVByte = rapid.OneOf(rapid.SampledFrom([]byte("xy")), rapid.SampledFrom([]byte("xy*")), rapid.Byte().Filter(func(b byte) bool { return b != '\n' }))
)

func genItem(r *rapid.T) ql.Item {
	var b []byte
	var sp []bool
	for range rapid.IntRange(1, 3).Draw(r, "len") {
		c := genVByte.Draw(r, "c")
		b = append(b, c)
		sp = append(sp, c == '*' && rapid.Bool().Draw(r, "special"))
	}
	it := ql.Item{Bytes: string(b), Special: sp}
	if !it.IsGlob() {
		it.Special = nil
	}
	return it
}

var genConstraint = rapid.Custom(func(r *rapid.T) ql.Constraint {
	c := ql.Constraint{Name: genName.Draw(r, "name"), Op: rapid.SampledFrom([]ql.Op{ql.Eq, ql.Ne}).Draw(r, "op")}
	if rapid.IntRange(0, 2).Draw(r, "set") == 0 {
		c.Value = ql.Value{Set: true}
		for range rapid.IntRange(1, 3).Draw(r, "members") {
			c.Value.Items = append(c.Value.Items, genItem(r))
		}
	} else {
		c.Value = ql.Value{Items: []ql.Item{genItem(r)}}
	}
	return c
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
		as = append(as, ql.Attr{Name: genName.Draw(r, "name"), Value: rapid.Custom(func(r *rapid.T) string {
			it := genItem(r)
			return it.Bytes
		}).Draw(r, "value")})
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
// blocks, whatever the scopes, and no memo is printed twice.
func TestOrderRespectsPragmas(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		n := rapid.IntRange(1, 6).Draw(r, "memos")
		type pair struct{ a, b int }
		var pairs []pair
		lines := make([][]string, n)
		for i := range n {
			lines[i] = append(lines[i], "filter="+genCovering.Draw(r, "f").String())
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
		out := answerLookup(load([]string{b.String()}, env), env, "memo:get:"+everyShortValue, nil)
		pos := map[int]int{}
		for i := range n {
			c := strings.Count(out, fmt.Sprintf("\nM%d\n", i))
			if c > 1 {
				r.Fatalf("M%d printed %d times:\n%s", i, c, out)
			}
			pos[i] = strings.Index(out, fmt.Sprintf("\nM%d\n", i))
		}
		for _, p := range pairs {
			if pos[p.a] >= 0 && pos[p.b] >= 0 && pos[p.a] > pos[p.b] {
				r.Fatalf("m%d should be before m%d:\n%s\n%s", p.a, p.b, b.String(), out)
			}
		}
	})
}

// genCovering builds filters over a and b with values from x, y and a
// glob byte, so most of them cover everyShortValue.
var genCovering = rapid.Custom(func(r *rapid.T) ql.Filter {
	var f ql.Filter
	for range rapid.IntRange(1, 2).Draw(r, "constraints") {
		var b []byte
		var sp []bool
		for range rapid.IntRange(1, 2).Draw(r, "len") {
			c := rapid.SampledFrom([]byte("xy*")).Draw(r, "c")
			b = append(b, c)
			sp = append(sp, c == '*')
		}
		it := ql.Item{Bytes: string(b), Special: sp}
		if !it.IsGlob() {
			it.Special = nil
		}
		op := ql.Eq
		if rapid.IntRange(0, 3).Draw(r, "ne") == 0 {
			op = ql.Ne
		}
		f.Constraints = append(f.Constraints, ql.Constraint{Name: rapid.SampledFrom([]string{"a", "b"}).Draw(r, "name"), Op: op, Value: ql.Value{Items: []ql.Item{it}}})
	}
	return f
})

// everyShortValue is a and b with every value of up to two bytes x and y.
const everyShortValue = "a=x a=y a=xx a=xy a=yx a=yy b=x b=y b=xx b=xy b=yx b=yy"
