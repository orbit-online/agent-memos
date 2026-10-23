package output

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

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

// listedText cuts a listing line's comment: text up to the first ` # `
// that isn't escaped.
func listedText(l string) string {
	for i := 0; i+3 <= len(l); i++ {
		if l[i] == '\\' {
			i++
			continue
		}
		if l[i:i+3] == " # " {
			return l[:i]
		}
	}
	return l
}

// models/written_form.als verbatimIntoCall: a listing line that isn't a
// glob, without its comment, reads in a call as the attribute it lists.
func TestListingLinesCopyIntoCalls(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		var b strings.Builder
		for i := range rapid.IntRange(1, 3).Draw(r, "memos") {
			fmt.Fprintf(&b, "-- m%d/pragmas --\n", i)
			for range rapid.IntRange(1, 2).Draw(r, "filters") {
				f := ql.Filter{Constraints: rapid.SliceOfN(genConstraint, 1, 2).Draw(r, "constraints")}
				// A txtar store is UTF-8, and has no form for a carriage
				// return.
				if g, ds := ql.ParseFilter([]byte(f.String())); len(ds) > 0 || len(ql.Check(g, ql.DefaultTypes)) > 0 ||
					!utf8.ValidString(f.String()) || strings.Contains(f.String(), "\r") {
					continue
				}
				fmt.Fprintf(&b, "filter=%s\n", f)
			}
			fmt.Fprintf(&b, "-- m%d/instructions --\nx\n", i)
		}
		set := load([]string{b.String()}, env)
		names := strings.Split(strings.TrimSuffix(answerLookup(set, env, "memo:list", nil), "\n"), "\n")
		if names[0] != "OK" {
			r.Fatalf("report lines in %q", names)
		}
		for _, nl := range names[min(2, len(names)):] {
			name := listedText(nl)
			// OK, an empty line, N's line, then its values.
			lines := strings.Split(strings.TrimSuffix(answerLookup(set, env, "memo:list:"+name, nil), "\n"), "\n")
			if lines[0] != "OK" {
				r.Fatalf("report lines in %q", lines)
			}
			for _, l := range lines[3:] {
				if strings.Contains(l, "[matching=glob]") {
					continue
				}
				text := listedText(l)
				read := env.Read([]byte(text), nil, nil)
				attrs := read.Notification.Attrs()
				var want []byte
				v := strings.TrimPrefix(text, name+"=")
				for i := 0; i < len(v); i++ {
					if v[i] == '\\' {
						i++
					}
					want = append(want, v[i])
				}
				if len(attrs) != 1 || attrs[0].Name != name || attrs[0].Value != string(want) {
					r.Fatalf("listing line %q reads as %v, malformed %v\nstore:\n%s", l, attrs, read.Malformed, b.String())
				}
			}
		}
	})
}

// Each clause of a scope as written reads back as a filter with the
// same constraints.
func TestScopeClausesReadBack(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		s := absorb(genScope.Draw(r, "scope"))
		if s.General() {
			return
		}
		for i, text := range strings.Split(s.String(), " | ") {
			f, ds := ql.ParseFilter([]byte(text))
			if len(ds) > 0 || len(f.Constraints) != len(s[i]) {
				r.Fatalf("clause %q of %q: %v", text, s, ds)
			}
			for j, c := range f.Constraints {
				if !c.Same(s[i][j]) {
					r.Fatalf("clause %q: constraint %d reads as %q", text, j, c)
				}
			}
		}
	})
}

func TestAbsorbIsIdempotent(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		s := absorb(genScope.Draw(r, "scope"))
		if again := absorb(s); again.String() != s.String() {
			r.Fatalf("%s absorbs again to %s", s, again)
		}
	})
}

// Sharing reorders the constraints within each clause and nothing else.
func TestShareOnlyReorders(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		scopes := rapid.SliceOfN(genScope, 1, 4).Draw(r, "scopes")
		for i, s := range share(scopes) {
			if len(s) != len(scopes[i]) {
				r.Fatalf("%s became %s", scopes[i], s)
			}
			for j, c := range s {
				key := func(c Clause) []string {
					var ks []string
					for _, k := range c {
						ks = append(ks, k.String())
					}
					slices.Sort(ks)
					return ks
				}
				if !slices.Equal(key(c), key(scopes[i][j])) {
					r.Fatalf("clause %d of %s became %s", j, scopes[i], s)
				}
			}
		}
	})
}
