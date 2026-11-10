package output

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/internal/gen"
	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/store"
)

// Properties ported from models/output.als, plus the ordering of
// Order 1 against random pragmas, and from models/reports.als,
// models/listings.als, models/listing_lines.als and
// models/written_form.als.

var env = ql.NewEnv(ql.DefaultTypes, "/home/u")

var genClause = rapid.Custom(func(r *rapid.T) Clause {
	return Clause(rapid.SliceOfN(gen.Constraint, 0, 2).Draw(r, "clause"))
})

var genScope = rapid.Custom(func(r *rapid.T) Scope {
	return Scope(rapid.SliceOfN(genClause, 1, 3).Draw(r, "scope"))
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
		n := gen.Notification.Draw(r, "n")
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
		n := gen.Notification.Draw(r, "n")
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
		out := answerLookup(load([]string{b.String()}, env), env, "memo:get:"+everyShortValue, nil, nil)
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
				f := ql.Filter{Constraints: rapid.SliceOfN(gen.Constraint, 1, 2).Draw(r, "constraints")}
				// A txtar store is UTF-8, and has no form for a carriage
				// return before a line feed (Layout).
				if g, ds := ql.ParseFilter([]byte(f.String())); len(ds) > 0 || len(ql.Check(g, ql.DefaultTypes)) > 0 ||
					!utf8.ValidString(f.String()) || strings.Contains(f.String(), "\r") {
					continue
				}
				fmt.Fprintf(&b, "filter=%s\n", f)
			}
			fmt.Fprintf(&b, "-- m%d/instructions --\nx\n", i)
		}
		set := load([]string{b.String()}, env)
		names := strings.Split(strings.TrimSuffix(answerLookup(set, env, "memo:list", nil, nil), "\n"), "\n")
		if names[0] != "OK" {
			r.Fatalf("report lines in %q", names)
		}
		for _, nl := range names[min(2, len(names)):] {
			name := listedText(nl)
			// OK, an empty line, N's line, then its values.
			lines := strings.Split(strings.TrimSuffix(answerLookup(set, env, "memo:list:"+name, nil, nil), "\n"), "\n")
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

// models/reports.als printedHasNoLineFeed, Reports 4: a line feed in
// the ATTRIBUTE or DETAIL of a report line is printed as `\n`, so every
// report line is one line. Report lines come first, up to the empty
// line or the end, and there is one MALFORMED: line per malformed
// written attribute.
func TestReportLinesAreOneLine(t *testing.T) {
	text := rapid.StringOfN(rapid.SampledFrom([]rune("a\n\\ ")), 1, 5, -1)
	rapid.Check(t, func(r *rapid.T) {
		var problems []store.Problem
		for range rapid.IntRange(0, 3).Draw(r, "problems") {
			problems = append(problems, store.Problem{Name: "p", Store: "s", Where: text.Draw(r, "where"), Msg: text.Draw(r, "msg")})
		}
		s := memoStore("s", mustFilter(r, "a=x"))
		s.Types = []store.Typing{{Name: "n", Type: "number"}}
		set := store.Load([]*store.Store{s}, problems)
		e := set.Env(env)
		var inj []ql.Injected
		for range rapid.IntRange(0, 2).Draw(r, "injected") {
			inj = append(inj, ql.Injected{Attr: ql.Attr{Name: "n", Value: text.Draw(r, "v")}, Store: "s", Last: true})
		}
		var written []string
		for range rapid.IntRange(0, 3).Draw(r, "written") {
			written = append(written, rapid.SampledFrom([]string{"a=x", "n=1", "n=", "a="}).Draw(r, "w")+text.Draw(r, "rest"))
		}
		read := e.Read([]byte(strings.Join(written, " ")), inj, nil)
		out := string(Get(Call{Set: set, Env: e, Read: read}))
		head, _, _ := strings.Cut(strings.TrimSuffix(out, "\n"), "\n\n")
		malformed := 0
		for _, l := range strings.Split(head, "\n") {
			switch {
			case strings.HasPrefix(l, "MALFORMED: "):
				malformed++
			case strings.HasPrefix(l, "BROKEN: "), l == "OK":
			default:
				r.Fatalf("line %q among the report lines of\n%s", l, out)
			}
		}
		if malformed != len(read.Malformed) {
			r.Fatalf("%d MALFORMED: lines for %d malformed attributes:\n%s", malformed, len(read.Malformed), out)
		}
		for _, p := range set.Problems {
			if l := "BROKEN: " + p.Name + ": " + strings.ReplaceAll(p.Detail(), "\n", `\n`); !slices.Contains(strings.Split(head, "\n"), l) {
				r.Fatalf("no line %q in\n%s", l, out)
			}
		}
	})
}

// genListed is a filter that overlaps the empty notification: = and !=
// constraints, on distinct names from a, b and c, with literal values or
// sets of x, y and z.
var genListed = rapid.Custom(func(r *rapid.T) ql.Filter {
	var f ql.Filter
	for _, name := range rapid.SliceOfNDistinct(rapid.SampledFrom([]string{"a", "b", "c"}), 1, 3, rapid.ID[string]).Draw(r, "names") {
		c := ql.Constraint{Name: name, Op: rapid.SampledFrom([]ql.Op{ql.Eq, ql.Ne}).Draw(r, "op")}
		members := rapid.SliceOfN(rapid.SampledFrom([]string{"x", "y", "z"}), 1, 3).Draw(r, "members")
		c.Value.Set = len(members) > 1 || rapid.Bool().Draw(r, "set")
		for _, m := range members {
			c.Value.Items = append(c.Value.Items, ql.Lit(m))
		}
		f.Constraints = append(f.Constraints, c)
	}
	return f
})

// models/listings.als listingOrderIsDetermined, Listings 3: lines are
// ordered by the first listed filter that names them, by the store
// order of its memo, then its place among the memo's filters, then by
// its constraints and the members of a set. An absent memo has no
// listed filter.
func TestListingOrder(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		var stores []*store.Store
		var names []string
		values := map[string][]string{}
		for i := range rapid.IntRange(1, 3).Draw(r, "stores") {
			s := memoStore(fmt.Sprint("s", i))
			for j := range rapid.IntRange(1, 2).Draw(r, "memos") {
				m := &store.Memo{Slug: fmt.Sprint("m", j), Instructions: "x", Disabled: rapid.IntRange(0, 3).Draw(r, "disabled") == 0}
				m.Filters = rapid.SliceOfN(genListed, 1, 2).Draw(r, "filters")
				m.FilterLocs = make([]store.Loc, len(m.Filters))
				s.Memos = append(s.Memos, m)
				if m.Disabled {
					continue
				}
				for _, f := range m.Filters {
					for _, c := range f.Constraints {
						if !slices.Contains(names, c.Name) {
							names = append(names, c.Name)
						}
						for _, it := range c.Value.Items {
							if !slices.Contains(values[c.Name], it.Bytes) {
								values[c.Name] = append(values[c.Name], it.Bytes)
							}
						}
					}
				}
			}
			stores = append(stores, s)
		}
		set := store.Load(stores, nil)
		body := func(answer string) string {
			_, b, _ := strings.Cut(answer, "\n\n")
			return b
		}
		want := ""
		for _, n := range names {
			want += n + "\n"
		}
		if got := listAnswer(set, ""); body(got) != want {
			r.Fatalf("memo:list answers\n%s\nwant\n%s", got, want)
		}
		for _, n := range names {
			want := n + "\n"
			for _, v := range values[n] {
				want += n + "=" + v + "\n"
			}
			if got := listAnswer(set, n); body(got) != want {
				r.Fatalf("memo:list:%s answers\n%s\nwant\n%s", n, got, want)
			}
		}
	})
}

// genListedItem is a value of bytes that listing lines escape, or that
// look like their comments: space, #, brackets, backslash, backtick and
// =, and * literal or special.
func genListedItem(r *rapid.T) ql.Item {
	var b []byte
	var sp []bool
	for range rapid.IntRange(1, 4).Draw(r, "len") {
		c := rapid.SampledFrom([]byte("x #[]\\*`=")).Draw(r, "c")
		b = append(b, c)
		sp = append(sp, c == '*' && rapid.Bool().Draw(r, "special"))
	}
	it := ql.Item{Bytes: string(b), Special: sp}
	if !it.IsGlob() {
		it.Special = nil
	}
	return it
}

var genDoc = rapid.StringOfN(rapid.SampledFrom([]rune("x #[]\\")), 0, 6, -1)

// models/listing_lines.als firstSeparatorEndsText,
// unescapedSeparatorEndsText and bracketMeansTags, Listings 4: the
// first ` # ` of a listing line ends its text, escaped or not, the text
// reads back as the attribute name or value listed, and the comment
// opens with `[` and has a `]` exactly when the line has tags.
func TestListingCommentSplit(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		typ := rapid.SampledFrom([]string{"string", "version"}).Draw(r, "type")
		var items []ql.Item
		var filters []ql.Filter
		for range rapid.IntRange(1, 3).Draw(r, "filters") {
			it := genListedItem(r)
			f := ql.Filter{Constraints: []ql.Constraint{{Name: "p", Op: ql.Eq, Value: ql.Value{Items: []ql.Item{it}}}}}
			if len(ql.Check(f, func(string) ql.Type { return map[string]ql.Type{"string": ql.String, "version": ql.Version}[typ] })) > 0 {
				continue
			}
			filters = append(filters, f)
			if !slices.ContainsFunc(items, it.Same) {
				items = append(items, it)
			}
		}
		if len(filters) == 0 {
			return
		}
		s := memoStore("s", filters...)
		s.Types = []store.Typing{{Name: "p", Type: typ}}
		docs := map[string]string{"p": genDoc.Draw(r, "name doc")}
		s.NameDocs = []store.Documentation{{Name: "p", Text: docs["p"]}}
		for _, it := range items {
			d := genDoc.Draw(r, "doc")
			docs["p="+it.Escape(func(b byte) bool { return b == '`' || b == '#' })] = d
			s.ValueDocs = append(s.ValueDocs, store.Documentation{Name: "p", Value: &ql.Value{Items: []ql.Item{it}}, Text: d})
		}
		got := listAnswer(store.Load([]*store.Store{s}, nil), "p")
		_, body, _ := strings.Cut(strings.TrimSuffix(got, "\n"), "\n\n")
		lines := strings.Split(body, "\n")
		if len(lines) != len(items)+1 {
			r.Fatalf("%d lines for %d values:\n%s", len(lines), len(items), got)
		}
		for i, l := range lines {
			text, comment, hasComment := strings.Cut(l, " # ")
			if u := listedText(l); u != text {
				r.Fatalf("%q: the first ` # ` ends the text at %d, the first unescaped one at %d", l, len(text), len(u))
			}
			tags := i == 0 && typ != "string"
			if i == 0 {
				if text != "p" {
					r.Fatalf("name line %q", l)
				}
			} else {
				f, ds := ql.ParseFilter([]byte(text))
				if len(ds) > 0 || len(f.Constraints) != 1 || f.Constraints[0].Name != "p" || len(f.Constraints[0].Value.Items) != 1 ||
					!f.Constraints[0].Value.Items[0].Same(items[i-1]) {
					r.Fatalf("value line %q reads as %v %v, want the value %q", l, f, ds, items[i-1].Bytes)
				}
				tags = items[i-1].IsGlob()
			}
			if got := strings.HasPrefix(comment, "[") && strings.Contains(comment, "]"); got != tags {
				r.Fatalf("%q: tags %v, want %v", l, got, tags)
			}
			doc := docs[text]
			if strings.HasPrefix(doc, "[") || strings.HasPrefix(doc, `\`) {
				doc = `\` + doc
			}
			if tags {
				_, comment, _ = strings.Cut(comment, "]")
				comment = strings.TrimPrefix(comment, " ")
			}
			if hasComment != (tags || doc != "") || comment != doc {
				r.Fatalf("%q: documentation %q, want %q", l, comment, doc)
			}
		}
	})
}

// models/written_form.als listingIsUnique, Listings 2: a listing is a
// function of the values as read, so spelling the values of the
// filters differently, with extra escapes or as sets of one member,
// prints the same answer.
func TestListingIsUnique(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		var plain, spelled []ql.Filter
		for range rapid.IntRange(1, 3).Draw(r, "filters") {
			it := genListedItem(r)
			canon := "p=" + it.String()
			var b strings.Builder
			for i := range len(it.Bytes) {
				c := it.Bytes[i]
				special := it.Special != nil && it.Special[i]
				if !special && (strings.IndexByte(" #[]\\`=*", c) >= 0 || rapid.Bool().Draw(r, "escape")) {
					b.WriteByte('\\')
				}
				b.WriteByte(c)
			}
			other := b.String()
			if rapid.Bool().Draw(r, "set") {
				other = "{" + strings.NewReplacer(",", `\,`).Replace(other) + "}"
			}
			plain = append(plain, mustFilter(r, canon))
			spelled = append(spelled, mustFilter(r, "p="+other))
		}
		a := listAnswer(store.Load([]*store.Store{memoStore("s", plain...)}, nil), "p")
		b := listAnswer(store.Load([]*store.Store{memoStore("s", spelled...)}, nil), "p")
		if a != b {
			r.Fatalf("one spelling lists\n%s\nthe other\n%s", a, b)
		}
	})
}
