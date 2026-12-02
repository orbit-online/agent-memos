package ql

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/internal/parse"
)

// Properties ported from models/query_language.als,
// models/written_form.als and models/value_order.als, over the
// generators in gen_test.go.

var env = testEnv

func TestItemRoundTrip(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		it := rapid.Custom(func(r *rapid.T) Item { return genValue(r, String, true) }).Draw(r, "item")
		f, ds := ParseFilter([]byte("a=" + it.String()))
		if len(ds) > 0 || f.Constraints[0].Value.Set || !f.Constraints[0].Value.Items[0].Same(it) {
			r.Fatalf("%q read back as %v (%v)", it.String(), f, ds)
		}
	})
}

func TestFilterRoundTrip(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		f := genFilter.Draw(r, "f")
		if len(f.Constraints) == 0 {
			return
		}
		got, ds := ParseFilter([]byte(f.String()))
		if len(ds) > 0 || len(got.Constraints) != len(f.Constraints) {
			r.Fatalf("%q: %v", f.String(), ds)
		}
		for i := range got.Constraints {
			if !got.Constraints[i].Same(f.Constraints[i]) {
				r.Fatalf("%q: constraint %d reads back as %q", f.String(), i, got.Constraints[i])
			}
		}
	})
}

func TestWrittenRoundTrip(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		a := Attr{genName.Draw(r, "name"), rapid.Custom(func(r *rapid.T) string { return genBytes(r, valByte, 1, 6, false).Bytes }).Draw(r, "v")}
		if types(a.Name) != String {
			a.Name = "a"
		}
		call := env.Read([]byte(a.String()), nil, nil)
		if got := call.Notification.Attrs(); len(got) != 1 || got[0] != a {
			r.Fatalf("%q read back as %v (%v)", a.String(), got, call.Malformed)
		}
	})
}

func singleValued(n Notification) []Notification {
	out := []Notification{{}}
	var names []string
	seen := map[string]bool{}
	for _, a := range n.Attrs() {
		if !seen[a.Name] {
			seen[a.Name] = true
			names = append(names, a.Name)
		}
	}
	for _, name := range names {
		var next []Notification
		for _, sv := range out {
			for _, v := range n.Values(name) {
				next = append(next, NewNotification(append(sv.Attrs(), Attr{name, v})...))
			}
		}
		out = next
	}
	return out
}

// Query requirements 7.
func TestMonotonicity(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		f := genFilter.Draw(r, "f")
		m, n := env.Compile(f), genNear(r, f)
		more := NewNotification(append(n.Attrs(), genAttr.Draw(r, "a"))...)
		if m.Covers(n) && !m.Covers(more) {
			r.Fatal("adding an attribute removed a cover")
		}
	})
}

// Query requirements 8, Covers 3.
func TestUnion(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		f := genFilter.Draw(r, "f")
		m, n := env.Compile(f), genNear(r, f)
		any := false
		for _, sv := range singleValued(n) {
			any = any || m.Covers(sv)
		}
		if any != m.Covers(n) {
			r.Fatalf("covers %v, single-valued notifications %v", m.Covers(n), any)
		}
	})
}

// overlaps is Overlaps where the test doesn't care whether it decided.
func overlaps(m Matcher, n Notification) bool {
	ok, _ := m.Overlaps(n)
	return ok
}

func TestCoversImpliesOverlaps(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		f := genFilter.Draw(r, "f")
		m, n := env.Compile(f), genNear(r, f)
		if m.Covers(n) && !overlaps(m, n) {
			r.Fatal("covers without overlapping")
		}
	})
}

// Overlaps against its definition: a witness value completes the
// notification, and no short value is missed.
func TestOverlapsWitness(t *testing.T) {
	alpha := []byte("xy/.*?")
	var short []string
	var gen func(string)
	gen = func(p string) {
		if p != "" {
			short = append(short, p)
		}
		if len(p) < 3 {
			for _, c := range alpha {
				gen(p + string(c))
			}
		}
	}
	gen("")
	rapid.Check(t, func(r *rapid.T) {
		f := genFilter.Draw(r, "f")
		m := env.Compile(f)
		for _, name := range m.names {
			cs := m.cons[name]
			t := cs[0].t
			if t != String && t != Path {
				continue
			}
			w, ok, exact := regularWitness(cs, t)
			if !exact {
				continue
			}
			if ok && (!someSat(cs, []string{w}) || !Fits(t, w)) {
				r.Fatalf("%s: witness %q fails", f, w)
			}
			if !ok {
				for _, v := range short {
					if Fits(t, v) && someSat(cs, []string{v}) {
						r.Fatalf("%s: no witness, but %q satisfies %s", f, v, name)
					}
				}
			}
		}
	})
}

// Overlaps is covers when the notification has every constrained name.
func TestOverlapsIsCoversWhenComplete(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		f := genFilter.Draw(r, "f")
		n := genNear(r, f)
		for _, c := range f.Constraints {
			if n.Values(c.Name) == nil {
				return
			}
		}
		m := env.Compile(f)
		if ok, decided := m.Overlaps(n); m.Covers(n) != ok || !decided {
			r.Fatalf("covers %v, overlaps %v (decided %v)", m.Covers(n), ok, decided)
		}
	})
}

// Overlaps stays fast on globs whose complement explodes: exact on the
// = side, capped on the != side, where hitting the cap leaves it
// undecided.
func TestOverlapsBounded(t *testing.T) {
	q := strings.Repeat("?", 30)
	for _, c := range []struct {
		filter            string
		overlaps, decided bool
	}{
		{"a=*0" + q + "01", true, true},
		{"a!=*0" + q + "01", true, true}, // a short witness turns up at once
		// The = item reads the same as the != item: decided before the
		// search.
		{"a=*0" + q + " a!=*0" + q, false, true},
		// Can't be satisfied, so the whole product is searched, and the
		// complement of *0?…? has 2^31 states: the search gives up.
		{"a=*0" + q + "x a!=*0" + q + "?", false, false},
	} {
		f, ds := ParseFilter([]byte(c.filter))
		if len(ds) > 0 {
			t.Fatal(ds)
		}
		start := time.Now()
		ok, decided := testEnv.Compile(f).Overlaps(Notification{})
		if ok != c.overlaps || decided != c.decided {
			t.Errorf("%s: overlaps %v, decided %v; want %v, %v", c.filter, ok, decided, c.overlaps, c.decided)
		}
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%s took %s", c.filter, d)
		}
	}
}

// Overlaps stays fast on many = constraints on one name: ones another
// implies take no part, and a choice among ε successors doesn't multiply
// the product. Both used to take seconds and give up undecided.
func TestOverlapsManyConstraints(t *testing.T) {
	var sets []string
	for i := range 11 {
		sets = append(sets, "0={*0,"+strconv.Itoa(i+1)+"}")
	}
	for _, c := range []struct {
		filter   string
		overlaps bool
	}{
		// From FuzzParseFilter: 22 copies of 0=0 and one 0=00.
		{strings.Repeat("0=0 ", 12) + "0=00" + strings.Repeat(" 0=0", 10), false},
		{strings.Join(sets, " "), true},
	} {
		f, ds := ParseFilter([]byte(c.filter))
		if len(ds) > 0 {
			t.Fatal(ds)
		}
		type answer struct{ ok, decided bool }
		done := make(chan answer, 1)
		go func() {
			ok, decided := testEnv.Compile(f).Overlaps(Notification{})
			done <- answer{ok, decided}
		}()
		select {
		case a := <-done:
			if a.ok != c.overlaps || !a.decided {
				t.Errorf("%s: overlaps %v, decided %v; want %v, true", c.filter, a.ok, a.decided, c.overlaps)
			}
		case <-time.After(500 * time.Millisecond):
			t.Errorf("%s: no answer within 500ms", c.filter)
		}
	}
}

// The version order is a total preorder: comparing is antisymmetric and
// transitive, and build metadata never counts.
func TestVersionOrder(t *testing.T) {
	sign := func(x int) int { return min(max(x, -1), 1) }
	rapid.Check(t, func(r *rapid.T) {
		a, b, c := genVersion(r), genVersion(r), genVersion(r)
		if sign(compareVersion(a, b)) != -sign(compareVersion(b, a)) {
			r.Fatalf("%q and %q compare both ways", a, b)
		}
		if compareVersion(a, b) <= 0 && compareVersion(b, c) <= 0 && compareVersion(a, c) > 0 {
			r.Fatalf("%q <= %q <= %q, but %q > %q", a, b, c, a, c)
		}
		if base, _, _ := strings.Cut(a, "+"); compareVersion(a, base+"+"+b) != 0 {
			r.Fatalf("%q and %q differ by build metadata only", a, base+"+"+b)
		}
	})
}

// neighbours returns values of type t at and around v: for a version,
// components and pre-releases added, for a number, a step either way.
func neighbours(t Type, v string) []string {
	if t == Number {
		x, _ := parseNumber(v)
		var out []string
		for _, d := range []string{"0", "0.5", "1", "-0.5", "-1", "0.01", "-0.01"} {
			y, _ := parseNumber(strings.TrimPrefix(d, "-"))
			if strings.HasPrefix(d, "-") {
				y.Neg(y)
			}
			out = append(out, y.Add(y, x).FloatString(3))
		}
		return out
	}
	base, _, _ := strings.Cut(v, "+")
	rel, _, _ := strings.Cut(base, "-")
	return []string{v, base + ".", base + "..", base + ".0", base + ".1", base + "-", base + "-.", rel + ".", rel + ".0.1", rel + "-a", base + "a", base + "1"}
}

// genUnsatFilter is a filter from genFilter plus two constraints on num
// or ver that no value meets together, since genFilter seldom draws such
// a pair.
var genUnsatFilter = rapid.Custom(func(r *rapid.T) Filter {
	f := genFilter.Draw(r, "f")
	name := rapid.SampledFrom([]string{"num", "ver"}).Draw(r, "name")
	v := Value{Items: []Item{genValue(r, types(name), false)}}
	ops := rapid.SampledFrom([][2]Op{{Lt, Gt}, {Lt, Ge}, {Le, Gt}, {Eq, Ne}, {Eq, Lt}, {Eq, Gt}}).Draw(r, "ops")
	f.Constraints = append(f.Constraints, Constraint{Name: name, Op: ops[0], Value: v}, Constraint{Name: name, Op: ops[1], Value: v})
	return f
})

// Overlaps on number and version names the notification lacks: two
// constraints that exclude each other are never satisfiable, and a filter
// that doesn't overlap has no value among the neighbours of its values
// and random ones that satisfies it.
func TestOrderedWitness(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		f := genUnsatFilter.Draw(r, "f")
		m := env.Compile(f)
		for _, name := range m.names {
			cs := m.cons[name]
			t := cs[0].t
			if t != Number && t != Version {
				continue
			}
			if orderedSatisfiable(cs, t) {
				if name == f.Constraints[len(f.Constraints)-1].Name {
					r.Fatalf("%s: %s satisfiable", f, name)
				}
				continue
			}
			var pool []string
			for _, c := range cs {
				for _, it := range c.items {
					pool = append(pool, neighbours(t, it.Bytes)...)
				}
				if c.op.Ordering() {
					pool = append(pool, neighbours(t, c.ord)...)
				}
			}
			for range 10 {
				pool = append(pool, genValue(r, t, false).Bytes)
			}
			for _, v := range pool {
				if Fits(t, v) && someSat(cs, []string{v}) {
					r.Fatalf("%s: unsatisfiable, but %q satisfies %s", f, v, name)
				}
			}
		}
	})
}

// models/query_language.als gating, Query requirements 5: a filter
// that constrains an attribute name covers only notifications that have
// it.
func TestGating(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		f := genFilter.Draw(r, "f")
		n := genNear(r, f)
		if !env.Compile(f).Covers(n) {
			return
		}
		for _, c := range f.Constraints {
			if n.Values(c.Name) == nil {
				r.Fatalf("%s covers %v, which has no %s", f, n.Attrs(), c.Name)
			}
		}
	})
}

// malformedValue returns a written attribute for name that is malformed
// but starts with name and `=` (Merging stores 4), or "" when the draw
// has none for the type.
func malformedValue(r *rapid.T, name string) string {
	bad := []string{"", "=x", "*", "x\\", "`"}
	switch types(name) {
	case String:
	case Path:
		bad = append(bad, "rel", "/a/")
	default:
		bad = append(bad, "zz")
	}
	return name + "=" + rapid.SampledFrom(bad).Draw(r, "bad")
}

// models/query_language.als malformedGivesSubset, Notifications 3 with
// Merging stores 4: a call whose explicit attribute is malformed, but
// starts with its name and `=`, gets a subset of the memos the call with
// a correct attribute in its place gets.
func TestMalformedGivesSubset(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		f := genFilter.Draw(r, "f")
		var written []string
		for _, a := range genNear(r, f).Attrs() {
			written = append(written, a.String())
		}
		var inj []Injected
		for _, a := range rapid.SliceOfN(genAttr, 0, 3).Draw(r, "injected") {
			inj = append(inj, Injected{Attr: a, Store: "s", Last: true})
		}
		good := genAttr.Draw(r, "good")
		bad := malformedValue(r, good.Name)
		correct := env.Read([]byte(strings.Join(append(written, good.String()), " ")), inj, nil)
		actual := env.Read([]byte(strings.Join(append(written, bad), " ")), inj, nil)
		if len(correct.Malformed) != len(actual.Malformed)-1 {
			return // good doesn't read back, or bad isn't malformed
		}
		m := env.Compile(f)
		if m.Covers(actual.Notification) && !m.Covers(correct.Notification) {
			r.Fatalf("%s covers %v (with %q) but not %v (with %q)", f,
				actual.Notification.Attrs(), bad, correct.Notification.Attrs(), good.String())
		}
	})
}

// hundredths is the decimal a genNumber value denotes, in hundredths.
func hundredths(v string) int {
	neg := strings.HasPrefix(v, "-")
	whole, frac, _ := strings.Cut(strings.TrimPrefix(v, "-"), ".")
	frac = (frac + "00")[:2]
	w, _ := strconv.Atoi(whole)
	f, _ := strconv.Atoi(frac)
	if neg {
		return -(w*100 + f)
	}
	return w*100 + f
}

// models/value_order.als numberOrderIsTotalPreorder: number values are
// equal and ordered as the decimals they denote.
func TestNumberOrder(t *testing.T) {
	sign := func(x int) int { return min(max(x, -1), 1) }
	rapid.Check(t, func(r *rapid.T) {
		a, b := genNumber(r), genNumber(r)
		got, ok := compare(Number, a, b)
		if want := sign(hundredths(a) - hundredths(b)); !ok || sign(got) != want {
			r.Fatalf("%q against %q compares %d (%v), want %d", a, b, got, ok, want)
		}
	})
}

// versionParts splits a version value as Versions 1 to 3 say: build
// metadata dropped, release and pre-release, each split into
// components, each component into runs, digit runs without their
// leading zeros.
func versionParts(v string) (rel, pre [][]string, hasPre bool) {
	v, _, _ = strings.Cut(v, "+")
	v, p, hasPre := strings.Cut(v, "-")
	comps := func(s string) [][]string {
		var out [][]string
		for _, c := range strings.Split(s, ".") {
			var runs []string
			for c != "" {
				i := 1
				for i < len(c) && isDigit(c[i]) == isDigit(c[0]) {
					i++
				}
				run := c[:i]
				if isDigit(run[0]) {
					run = "d" + strings.TrimLeft(run, "0")
				} else {
					run = "t" + run
				}
				runs = append(runs, run)
				c = c[i:]
			}
			out = append(out, runs)
		}
		return out
	}
	if hasPre {
		pre = comps(p)
	}
	rel = comps(v)
	for i, c := range rel {
		if len(c) == 0 {
			rel[i] = []string{"d"} // an empty release component counts as 0
		}
	}
	return rel, pre, hasPre
}

// models/value_order.als versionEqualityIsPartwise: two version values
// are equal, neither sorting before the other, exactly when their
// releases are equal component by component, a missing or empty
// component counting as 0, and both have no pre-release or equal ones.
func TestVersionEqualityIsPartwise(t *testing.T) {
	zero := []string{"d"}
	rapid.Check(t, func(r *rapid.T) {
		a := genVersion(r)
		b := genVersion(r)
		if rapid.Bool().Draw(r, "near") {
			// Spellings of a that are equal or nearly so.
			b, _, _ = strings.Cut(a, "+")
			rel, pre, hasPre := strings.Cut(b, "-")
			rel += rapid.SampledFrom([]string{"", ".0", ".00", ".", ".1"}).Draw(r, "rel")
			if i := strings.IndexAny(rel, "0123456789"); i >= 0 && rapid.Bool().Draw(r, "pad") {
				rel = rel[:i] + "0" + rel[i:]
			}
			b = rel
			if hasPre {
				b += "-" + pre + rapid.SampledFrom([]string{"", ".0", "0"}).Draw(r, "pre")
			}
			b += rapid.SampledFrom([]string{"", "+x"}).Draw(r, "build")
		}
		ra, pa, hpa := versionParts(a)
		rb, pb, hpb := versionParts(b)
		want := hpa == hpb && len(pa) == len(pb)
		for i := range max(len(ra), len(rb)) {
			x, y := zero, zero
			if i < len(ra) {
				x = ra[i]
			}
			if i < len(rb) {
				y = rb[i]
			}
			want = want && slices.Equal(x, y)
		}
		for i := range min(len(pa), len(pb)) {
			want = want && slices.Equal(pa[i], pb[i])
		}
		if got := compareVersion(a, b) == 0; got != want {
			r.Fatalf("%q and %q equal %v, partwise %v", a, b, got, want)
		}
	})
}

// genBroken is a generated filter, written notification or text with
// lookups, often broken: bytes inserted from those the notation gives a
// meaning, or removed.
var genBroken = rapid.Custom(func(r *rapid.T) []byte {
	var s string
	switch rapid.IntRange(0, 2).Draw(r, "kind") {
	case 0:
		s = genFilter.Draw(r, "filter").String()
	case 1:
		var ws []string
		for range rapid.IntRange(0, 3).Draw(r, "attrs") {
			ws = append(ws, genAttr.Draw(r, "attr").String())
		}
		s = strings.Join(ws, " ")
	default:
		s = rapid.SampledFrom([]string{"a `memo:list` b", "`memo:list:a`", "`memo:get:a=b c=d`x", "`memo:`memo:list`"}).Draw(r, "text")
	}
	for range rapid.IntRange(0, 3).Draw(r, "edits") {
		i := rapid.IntRange(0, len(s)).Draw(r, "at")
		if rapid.Bool().Draw(r, "insert") || i == len(s) {
			s = s[:i] + string(rapid.SampledFrom([]byte("\\ \t\n{},*?=!<>[]`:")).Draw(r, "byte")) + s[i:]
		} else {
			s = s[:i] + s[i+1:]
		}
	}
	return []byte(s)
})

// unread reports whether a parse left bytes its grammar didn't read.
func unread(n *parse.Node) bool {
	return slices.ContainsFunc(n.Diags(), func(d parse.Diag) bool { return d.Msg == parse.Unread })
}

// The syntax trees of filters, written notifications and text print
// back as their input, broken or not.
func TestTreesRoundTrip(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		src := genBroken.Draw(r, "src")
		for name, tree := range map[string]func([]byte) *parse.Node{"filter": FilterTree, "notification": NotificationTree, "text": TextTree} {
			if n := tree(src); n.String() != string(src) || unread(n) {
				r.Fatalf("%s %q prints as %q, unread bytes %v", name, src, n.String(), unread(n))
			}
		}
	})
}

// hostileByte is a byte the notation gives a meaning, or any.
var hostileByte = rapid.OneOf(rapid.SampledFrom([]byte("\\ \t\n{},*?=!<>[]`:ab")), rapid.Byte())

// genHostileItem is an item of those bytes, its glob bytes special or not.
var genHostileItem = rapid.Custom(func(r *rapid.T) Item {
	var it Item
	var sp []bool
	for range rapid.IntRange(0, 4).Draw(r, "len") {
		c := hostileByte.Draw(r, "c")
		it.Bytes += string([]byte{c})
		sp = append(sp, (c == '*' || c == '?') && rapid.Bool().Draw(r, "special"))
	}
	if slices.Contains(sp, true) {
		it.Special = sp
	}
	return it
})

// pick returns a child of root of kind k that ok accepts, nil when none.
func pick(r *rapid.T, root *parse.Node, k parse.Kind, ok func(*parse.Node) bool) *parse.Node {
	var ns []*parse.Node
	for _, n := range root.Kids {
		if n.Kind == k && ok(n) {
			ns = append(ns, n)
		}
	}
	if len(ns) == 0 {
		return nil
	}
	return ns[rapid.IntRange(0, len(ns)-1).Draw(r, "node")]
}

// others are the texts of root's children of kind k but n.
func others(root, n *parse.Node, k parse.Kind) []string {
	var out []string
	for _, c := range root.Kids {
		if c.Kind == k && c != n {
			out = append(out, c.String())
		}
	}
	return out
}

// Setting any value of a constraint changes no other constraint, and
// the constraint reads back with that value; only an empty item or one
// with a line feed is refused.
func TestSetValueKeepsStructure(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		root := FilterTree(genBroken.Draw(r, "src"))
		c := pick(r, root, KConstraint, func(n *parse.Node) bool { return n.Diag == nil })
		if c == nil {
			return
		}
		v := Value{Set: rapid.Bool().Draw(r, "set")}
		v.Items = rapid.SliceOfN(genHostileItem, 1, 3).Draw(r, "items")
		if !v.Set {
			v.Items = v.Items[:1]
		}
		got, err := SetValue(root, c, v)
		bad := slices.ContainsFunc(v.Items, func(it Item) bool { return it.Bytes == "" || strings.Contains(it.Bytes, "\n") })
		if (err != nil) != bad {
			r.Fatalf("%v: error %v, want one %v", v, err, bad)
		}
		if err != nil {
			return
		}
		at := slices.Index(root.Kids, c)
		n := got.Kids[at]
		if len(got.Kids) != len(root.Kids) || !slices.Equal(others(root, c, KConstraint), others(got, n, KConstraint)) {
			r.Fatalf("%v set in %q: %q", v, root.String(), got.String())
		}
		if len(n.Diags()) > 0 {
			r.Fatalf("%v set in %q: %q is broken: %v", v, root.String(), got.String(), n.Diags())
		}
		w := constraintOf(n).Value
		if w.Set != v.Set || len(w.Items) != len(v.Items) || !slices.EqualFunc(w.Items, v.Items, Item.Same) {
			r.Fatalf("%v set in %q reads back as %v", v, root.String(), w)
		}
	})
}

// Setting any value of a written attribute changes no other attribute,
// and the attribute reads back with that value; only an empty value or
// one with a line feed is refused.
func TestSetAttrValueKeepsStructure(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		root := NotificationTree(genBroken.Draw(r, "src"))
		a := pick(r, root, KAttr, func(n *parse.Node) bool { return n.Kid(KName) != nil && text(n.Kid(KOp)) == "=" })
		if a == nil {
			return
		}
		v := string(rapid.SliceOfN(hostileByte, 0, 6).Draw(r, "value"))
		got, err := SetAttrValue(root, a, v)
		if bad := v == "" || strings.Contains(v, "\n"); (err != nil) != bad {
			r.Fatalf("%q: error %v, want one %v", v, err, bad)
		}
		if err != nil {
			return
		}
		n := got.Kids[slices.Index(root.Kids, a)]
		if len(got.Kids) != len(root.Kids) || !slices.Equal(others(root, a, KAttr), others(got, n, KAttr)) {
			r.Fatalf("%q set in %q: %q", v, root.String(), got.String())
		}
		if len(n.Diags()) > 0 || unescape(n.Kid(KValue)).Bytes != v {
			r.Fatalf("%q set in %q reads back as %q (%v)", v, root.String(), unescape(n.Kid(KValue)).Bytes, n.Diags())
		}
	})
}

// Setting text between lookups keeps the lookups and reads back as the
// text; it is refused exactly where the text, set as it is, would read
// as a lookup or change one.
func TestSetTextKeepsLookups(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) {
		root := TextTree([]byte(rapid.SampledFrom([]string{"a `memo:list` b", "`memo:list:a``memo:get:a=b`", "x `memo:list", "`memo:x `memo:list` y"}).Draw(r, "src")))
		c := pick(r, root, KChars, func(*parse.Node) bool { return true })
		if c == nil {
			return
		}
		v := rapid.OneOf(rapid.SampledFrom([]string{"`memo:list`", "`", "`memo:", "\\", "memo:list`", "`memo:get:a=\\ `"}),
			rapid.StringOfN(rapid.SampledFrom([]rune("`memo:listget=a\\ ")), 0, 12, -1)).Draw(r, "text")
		got, err := SetText(root, c, v)
		lookups := func(n *parse.Node) []Lookup { return FindLookups([]byte(n.String())) }
		naive := TextTree(edit(root, c.Span, v))
		var want []string
		for _, l := range lookups(root) {
			want = append(want, root.String()[l.Span.Start:l.Span.End])
		}
		var have []string
		in := false
		for _, l := range lookups(naive) {
			have = append(have, naive.String()[l.Span.Start:l.Span.End])
			in = in || l.Span.End > c.Span.Start && l.Span.Start < c.Span.Start+len(v)
		}
		if bad := in || !slices.Equal(want, have); (err != nil) != bad {
			r.Fatalf("%q set in %q: error %v, want one %v", v, root.String(), err, bad)
		}
		if err == nil && got.String()[c.Span.Start:c.Span.Start+len(v)] != v {
			r.Fatalf("%q set in %q: %q", v, root.String(), got.String())
		}
	})
}
