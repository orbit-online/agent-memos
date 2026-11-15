package ql

import (
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/orbit-online/agent-memos/internal/parse"
)

// Env is what matching depends on besides filters and notifications.
type Env struct {
	Types Types
	// Omitted reports the attribute names whose type is omitted
	// (memo.md, Store problems, `unknown-type`); nil means none.
	Omitted func(name string) bool
	// Home is the home directory read as a path value, with trailing
	// slashes removed, or "" when it can't be determined.
	Home string
}

// NewEnv returns an Env for home as found.
func NewEnv(types Types, home string) Env {
	return Env{Types: types, Home: strings.TrimRight(ReadPath(home), "/")}
}

// HomeOK reports whether `~` can be expanded: the home directory fits
// `path`.
func (e Env) HomeOK() bool { return IsPathForm(e.Home) }

func (e Env) omitted(name string) bool { return e.Omitted != nil && e.Omitted(name) }

// TypeOf returns the type of an attribute name.
func (e Env) TypeOf(name string) Type {
	if e.Types == nil {
		return String
	}
	return e.Types(name)
}

// tilde reports whether a path value starts with a literal `~`.
func tilde(it Item) bool { return strings.HasPrefix(it.Bytes, "~") && !it.special(0) }

// expand replaces the leading `~` of a path value with the home directory.
func (e Env) expand(it Item) Item {
	if !tilde(it) {
		return it
	}
	out := Item{Bytes: e.Home + it.Bytes[1:]}
	if it.Special != nil {
		out.Special = append(make([]bool, len(e.Home)), it.Special[1:]...)
	}
	return out
}

// Check checks a filter's values against the types of their attribute
// names. Every diagnostic is a problem.
func Check(f Filter, types Types) []parse.Diag {
	var diags []parse.Diag
	for _, c := range f.Constraints {
		t := types(c.Name)
		bad := func(msg string) { diags = append(diags, parse.Diag{Span: c.Span, Msg: msg}) }
		if c.Op.Ordering() {
			switch {
			case !t.Ordered():
				bad("ordering constraint on " + t.String() + " " + c.Name)
				continue
			case c.Value.Set:
				bad("ordering constraint with a set")
				continue
			case c.Value.Items[0].IsGlob():
				bad("glob in an ordering constraint")
				continue
			}
		}
		for _, it := range c.Value.Items {
			if t == Path {
				it.Bytes = ReadPath(it.Bytes)
			}
			switch {
			case it.IsGlob() && !t.globs():
				bad("glob in a " + t.String() + " value")
			case !Fits(t, it.Bytes) && !(t == Path && IsRelativePathForm(it.Bytes)):
				bad("value " + it.String() + " doesn't fit " + t.String())
			}
		}
	}
	return diags
}

type cons struct {
	op    Op
	t     Type
	items []Item
	nfas  []*nfa
	ord   string // the value of an ordering constraint
}

func (c cons) sat(v string) bool {
	if c.t == Path && rootLen(v) == 0 {
		return false // no usable home directory or store directory (memo.md, `path`)
	}
	if c.op.Ordering() {
		r, ok := compare(c.t, v, c.ord)
		if !ok {
			return false
		}
		switch c.op {
		case Lt:
			return r < 0
		case Le:
			return r <= 0
		case Gt:
			return r > 0
		default:
			return r >= 0
		}
	}
	m := false
	for i, it := range c.items {
		if c.nfas[i] != nil {
			m = c.nfas[i].match(v)
		} else {
			m = matchItem(it, c.t, v)
		}
		if m {
			break
		}
	}
	return m == (c.op == Eq)
}

// Matcher is a filter compiled for matching in an Env.
type Matcher struct {
	names []string
	cons  map[string][]cons
	never bool
}

// relative reports whether a path value is relative.
func relative(it Item) bool { return rootLen(it.Bytes) == 0 && !tilde(it) }

// Resolve reads the path values of a filter (memo.md, `path`): on Windows
// every `\` becomes `/`, and a relative value becomes the path it leads
// to from the store directory, so the filter can be matched and written
// in a scope. Relative values that lead nowhere stay.
func (e Env) Resolve(f Filter) Filter {
	out := Filter{Dir: f.Dir, Constraints: slices.Clone(f.Constraints)}
	for i, c := range out.Constraints {
		if e.TypeOf(c.Name) != Path {
			continue
		}
		c.Value.Items = slices.Clone(c.Value.Items)
		for j := range c.Value.Items {
			c.Value.Items[j].Bytes = ReadPath(c.Value.Items[j].Bytes)
		}
		out.Constraints[i] = c
		if !slices.ContainsFunc(c.Value.Items, relative) {
			continue
		}
		for j, it := range c.Value.Items {
			if !relative(it) {
				continue
			}
			if p, ok := ResolvePath(f.Dir, it.Bytes); ok {
				r := Item{Bytes: p}
				if it.Special != nil {
					r.Special = append(make([]bool, len(p)-len(it.Bytes)), it.Special...)
				}
				c.Value.Items[j] = r
			}
		}
		c.Text = "" // written as the path it leads to (Scope 1)
		out.Constraints[i] = c
	}
	return out
}

// LeadsNowhere reports whether a filter has a relative path value that
// leads nowhere: its store has no store directory, or a `..` leads
// above `/`.
func (e Env) LeadsNowhere(f Filter) bool {
	for _, c := range e.Resolve(f).Constraints {
		if e.TypeOf(c.Name) == Path && slices.ContainsFunc(c.Value.Items, relative) {
			return true
		}
	}
	return false
}

// Compile prepares a checked filter for matching.
func (e Env) Compile(f Filter) Matcher {
	f = e.Resolve(f)
	m := Matcher{cons: map[string][]cons{}}
	for _, c := range f.Constraints {
		t := e.TypeOf(c.Name)
		if strings.HasPrefix(c.Name, "@") || e.omitted(c.Name) {
			m.never = true // no extensions; an omitted name constrains nothing
		}
		k := cons{op: c.Op, t: t}
		for _, it := range c.Value.Items {
			if t == Path && tilde(it) {
				if !e.HomeOK() {
					m.never = true // the `home` problem omits the filter
				}
				it = e.expand(it)
			}
			if t == Path && relative(it) {
				m.never = true // the `relative-path` problem omits the filter
			}
			k.items = append(k.items, it)
			var n *nfa
			if it.IsGlob() {
				n = compileGlob(it, t)
			}
			k.nfas = append(k.nfas, n)
		}
		if c.Op.Ordering() {
			k.ord = c.Value.Items[0].Bytes
		}
		if _, ok := m.cons[c.Name]; !ok {
			m.names = append(m.names, c.Name)
		}
		m.cons[c.Name] = append(m.cons[c.Name], k)
	}
	return m
}

// someSat reports whether one of vs satisfies all of cs: one single-valued
// notification takes one value per attribute name.
func someSat(cs []cons, vs []string) bool {
	return slices.ContainsFunc(vs, func(v string) bool {
		for _, c := range cs {
			if !c.sat(v) {
				return false
			}
		}
		return true
	})
}

// Covers reports whether the filter covers n.
func (m Matcher) Covers(n Notification) bool {
	if m.never {
		return false
	}
	for _, name := range m.names {
		if !someSat(m.cons[name], n.Values(name)) {
			return false
		}
	}
	return true
}

// Overlaps reports whether the filter covers some completion of n.
// decided is false when the search gave up (searchLimit): overlaps is
// then false, and the answer unknown.
func (m Matcher) Overlaps(n Notification) (overlaps, decided bool) {
	if m.never {
		return false, true
	}
	decided = true
	for _, name := range m.names {
		cs := m.cons[name]
		if vs := n.Values(name); vs != nil {
			if !someSat(cs, vs) {
				return false, true
			}
		} else if ok, exact := satisfiable(cs); !exact {
			decided = false
		} else if !ok {
			return false, true
		}
	}
	return decided, decided
}

// satisfiable reports whether some value a notification can have for the
// constraints' attribute name satisfies all of them. exact is false when
// that couldn't be decided.
func satisfiable(cs []cons) (ok, exact bool) {
	switch t := cs[0].t; {
	case t == Boolean:
		return someSat(cs, []string{"true", "false"}), true
	case t.Ordered():
		return orderedSatisfiable(cs, t), true
	default:
		_, ok, exact := regularWitness(cs, t)
		return ok, exact
	}
}

// orderedSatisfiable: candidates are the members of any = constraint; with
// none, the bounds of the ordering constraints minus the != points.
func orderedSatisfiable(cs []cons, t Type) bool {
	for _, c := range cs {
		if c.op == Eq {
			for _, it := range c.items {
				if someSat(cs, []string{it.Bytes}) {
					return true
				}
			}
			return false
		}
	}
	if t == Version {
		return versionSatisfiable(cs)
	}
	lo, hi := domain(t)
	loIn, hiIn := true, t == FullDate
	var excl []*big.Rat
	for _, c := range cs {
		x, _ := ordinal(t, c.ord)
		switch c.op {
		case Ne:
			for _, it := range c.items {
				x, _ := ordinal(t, it.Bytes)
				excl = append(excl, x)
			}
		case Gt, Ge:
			if lo == nil || x.Cmp(lo) > 0 || (x.Cmp(lo) == 0 && c.op == Gt) {
				lo, loIn = x, c.op == Ge
			}
		case Lt, Le:
			if hi == nil || x.Cmp(hi) < 0 || (x.Cmp(hi) == 0 && c.op == Lt) {
				hi, hiIn = x, c.op == Le
			}
		}
	}
	excluded := func(x *big.Rat) bool {
		return slices.ContainsFunc(excl, func(e *big.Rat) bool { return e.Cmp(x) == 0 })
	}
	if t != FullDate { // dense: fractions
		if lo == nil || hi == nil {
			return true
		}
		switch r := lo.Cmp(hi); {
		case r < 0:
			return true
		case r == 0:
			return loIn && hiIn && !excluded(lo)
		}
		return false
	}
	one := big.NewRat(1, 1)
	x := new(big.Rat).Set(lo)
	if !loIn {
		x.Add(x, one)
	}
	for range len(excl) + 1 {
		if r := x.Cmp(hi); r > 0 || (r == 0 && !hiIn) {
			return false
		}
		if !excluded(x) {
			return true
		}
		x = new(big.Rat).Add(x, one)
	}
	return false
}

// domain returns the least value and the least value above every value of
// an ordered type, nil where it has none. For full-date both bounds are
// days that exist.
func domain(t Type) (*big.Rat, *big.Rat) {
	switch t {
	case Number:
		return nil, nil
	case FullDate:
		lo, _ := parseFullDate("0000-01-01")
		hi, _ := parseFullDate("9999-12-31")
		return lo, hi
	case PartialTime:
		return new(big.Rat), big.NewRat(86400, 1)
	}
	lo, _ := parseDateTime("0000-01-01T00:00:00+23:59")
	hi, _ := parseDateTime("9999-12-31T23:59:59-23:59")
	return lo, hi.Add(hi, big.NewRat(1, 1))
}

// versionSatisfiable decides version constraints without an = constraint
// by candidates: the inclusive bounds, and as many versions strictly
// between the bounds as there are != points, plus one.
func versionSatisfiable(cs []cons) bool {
	var lo, hi *cons
	n := 1
	for i, c := range cs {
		switch c.op {
		case Ne:
			n += len(c.items)
		case Gt, Ge:
			if r := compareVersion(c.ord, lo.bound()); lo == nil || r > 0 || (r == 0 && c.op == Gt) {
				lo = &cs[i]
			}
		case Lt, Le:
			if r := compareVersion(c.ord, hi.bound()); hi == nil || r < 0 || (r == 0 && c.op == Lt) {
				hi = &cs[i]
			}
		}
	}
	var cands []string
	if lo != nil && lo.op == Ge {
		cands = append(cands, lo.ord)
	}
	if hi != nil && hi.op == Le {
		cands = append(cands, hi.ord)
	}
	return someSat(cs, append(cands, versionsBetween(lo.bound(), hi.bound(), lo != nil, hi != nil, n)...))
}

func (c *cons) bound() string {
	if c == nil {
		return ""
	}
	return c.ord
}

// versionsBetween returns n versions strictly between lo and hi, no two
// equal, or all there are when there are fewer. A bound is left out
// without hasLo or hasHi.
func versionsBetween(lo, hi string, hasLo, hasHi bool, n int) []string {
	release := func(s string) string {
		s, _, _ = strings.Cut(s, "+")
		s, _, _ = strings.Cut(s, "-")
		return s
	}
	var cands []string
	switch {
	case hasLo && strings.Contains(strings.SplitN(lo, "+", 2)[0], "-"):
		// The least version above one with a pre-release appends an
		// empty component to it: 5-rc, 5-rc., 5-rc.., and so on.
		base, _, _ := strings.Cut(lo, "+")
		for j := 1; j <= n; j++ {
			cands = append(cands, base+strings.Repeat(".", j))
		}
	case hasLo:
		// The release of lo, m zero components and 1 is above lo, and
		// below hi once the zeros reach past the first component where
		// hi's release is greater.
		rel := release(lo)
		k := strings.Count(rel, ".") + 1
		if hasHi {
			k = max(k, strings.Count(release(hi), ".")+1)
		}
		for m := range k + n + 1 {
			cands = append(cands, rel+strings.Repeat(".0", m)+".1")
		}
	case hasHi:
		// Pre-releases of empty components sort before hi's release and
		// before 0's: 5-, 5-., 5-.., and 0-, 0-., 0-.., the least versions.
		for _, rel := range []string{release(hi), "0"} {
			for m := range n {
				cands = append(cands, rel+"-"+strings.Repeat(".", m))
			}
		}
	default:
		for j := range n {
			cands = append(cands, strconv.Itoa(j))
		}
	}
	return slices.DeleteFunc(cands, func(v string) bool {
		return (hasLo && compareVersion(v, lo) <= 0) || (hasHi && compareVersion(v, hi) >= 0)
	})
}

// pathForm accepts the expanded values of the path type: `/`, or `/`
// separated elements that are neither empty, `.` nor `..`.
func pathForm() *nfa {
	n := &nfa{}
	start, root, slash, dot, dotdot, seg := n.state(), n.state(), n.state(), n.state(), n.state(), n.state()
	// Any byte but . and /, which are 0x2E and 0x2F.
	other := func(from, to int) {
		n.add(from, edge{lo: 0, hi: '.' - 1, to: to})
		n.add(from, edge{lo: '/' + 1, hi: 255, to: to})
	}
	n.add(start, lit('/', root))
	if Windows { // a drive: a letter, `:` and `/`
		letter, colon := n.state(), n.state()
		n.add(start, edge{lo: 'A', hi: 'Z', to: letter})
		n.add(start, edge{lo: 'a', hi: 'z', to: letter})
		n.add(letter, lit(':', colon))
		n.add(colon, lit('/', root))
	}
	for _, s := range []int{root, slash} {
		n.add(s, lit('.', dot))
		other(s, seg)
	}
	n.add(dot, lit('.', dotdot))
	other(dot, seg)
	n.add(dotdot, lit('.', seg))
	other(dotdot, seg)
	n.add(seg, lit('.', seg))
	other(seg, seg)
	n.add(seg, lit('/', slash))
	// Two accepting states: root and seg. Fold them into one.
	acc := n.state()
	n.eps[root] = append(n.eps[root], acc)
	n.eps[seg] = append(n.eps[seg], acc)
	n.accept = acc
	return n
}

// union returns an NFA accepting what any of ns accepts.
func union(ns []*nfa) *nfa {
	u := &nfa{}
	start := u.state()
	accept := u.state()
	for _, n := range ns {
		off := len(u.edges)
		for s := range n.edges {
			u.state()
			for _, e := range n.edges[s] {
				e.to += off
				u.add(off+s, e)
			}
			for _, t := range n.eps[s] {
				u.eps[off+s] = append(u.eps[off+s], t+off)
			}
		}
		u.eps[start] = append(u.eps[start], off)
		u.eps[off+n.accept] = append(u.eps[off+n.accept], accept)
	}
	u.accept = accept
	return u
}

// searchLimit caps the nodes regularWitness visits. Complementing a !=
// glob is exponential in the worst case (`*0??…?`); past the cap the
// search gives up undecided.
const searchLimit = 1 << 16

// regularWitness searches the product of the constraints' automata for a
// shortest value without a line feed that every = constraint matches, no
// != constraint matches, and that has the form of its type. An = side
// automaton takes part by single states, so their product stays
// polynomial in the automata's sizes; a != side one by sets of states, its
// complement. The product is exponential in the number of automata, so a
// constraint that another one implies takes no part, and an = side
// automaton is in a state a byte entered, not in each state the ε edges
// lead on to from there. exact is false when the search hit searchLimit,
// and ok is then false too.
func regularWitness(cs []cons, t Type) (w string, ok, exact bool) {
	// An = item that reads the same as a != item matches nothing the
	// != item lets through.
	ruledOut := func(it Item) bool {
		return slices.ContainsFunc(cs, func(c cons) bool {
			return c.op == Ne && slices.ContainsFunc(c.items, it.Same)
		})
	}
	type side struct {
		op    Op
		items []Item
		nfas  []*nfa
	}
	// subset reports whether every item of x reads the same as one of y.
	subset := func(x, y []Item) bool {
		return !slices.ContainsFunc(x, func(it Item) bool { return !slices.ContainsFunc(y, it.Same) })
	}
	// implies reports whether a value a lets through b lets through too.
	implies := func(a, b side) bool {
		if a.op != b.op {
			return false
		}
		if a.op == Eq {
			return subset(a.items, b.items)
		}
		return subset(b.items, a.items)
	}
	var sides []side
	for _, c := range cs {
		s := side{op: c.op}
		for i, it := range c.items {
			if c.op == Eq && ruledOut(it) {
				continue
			}
			n := c.nfas[i]
			if n == nil {
				n = compileGlob(it, t)
			}
			s.items = append(s.items, it)
			s.nfas = append(s.nfas, n)
		}
		switch {
		case len(s.items) == 0 && c.op == Eq:
			return "", false, true
		case len(s.items) == 0,
			slices.ContainsFunc(sides, func(k side) bool { return implies(k, s) }):
			continue
		}
		sides = slices.DeleteFunc(sides, func(k side) bool { return implies(s, k) })
		sides = append(sides, s)
	}
	var pos, neg []*nfa
	for _, s := range sides {
		if s.op == Eq {
			pos = append(pos, union(s.nfas))
		} else {
			neg = append(neg, union(s.nfas))
		}
	}
	if t == Path {
		pos = append(pos, pathForm())
	}
	alpha := alphabet(append(append([]*nfa(nil), pos...), neg...))
	sorted := func(set map[int]bool) []int {
		out := make([]int, 0, len(set))
		for k := range set {
			out = append(out, k)
		}
		slices.Sort(out)
		return out
	}
	type node struct {
		pos  []int
		neg  []map[int]bool
		word string
	}
	key := func(n node) string {
		var b strings.Builder
		for _, s := range n.pos {
			b.WriteString(strconv.Itoa(s))
			b.WriteByte(',')
		}
		for _, set := range n.neg {
			b.WriteByte('|')
			for _, k := range sorted(set) {
				b.WriteString(strconv.Itoa(k))
				b.WriteByte(',')
			}
		}
		return b.String()
	}
	accepts := func(n node) bool {
		for i, s := range n.pos {
			if !pos[i].closure(map[int]bool{s: true})[pos[i].accept] {
				return false
			}
		}
		for i, set := range n.neg {
			if set[neg[i].accept] {
				return false
			}
		}
		return true
	}
	var queue []node
	seen := map[string]bool{}
	// push queues every choice of one state per = side automaton, and
	// reports false when that would visit more than searchLimit nodes.
	push := func(choices [][]int, ns []map[int]bool, word string) bool {
		idx := make([]int, len(choices))
		for {
			p := make([]int, len(choices))
			for i, c := range choices {
				p[i] = c[idx[i]]
			}
			n := node{p, ns, word}
			if k := key(n); !seen[k] {
				if len(seen) == searchLimit {
					return false
				}
				seen[k] = true
				queue = append(queue, n)
			}
			i := len(idx) - 1
			for ; i >= 0; i-- {
				if idx[i]++; idx[i] < len(choices[i]) {
					break
				}
				idx[i] = 0
			}
			if i < 0 {
				return true
			}
		}
	}
	starts := make([][]int, len(pos))
	for i := range pos {
		starts[i] = []int{0}
	}
	negStart := make([]map[int]bool, len(neg))
	for i, n := range neg {
		negStart[i] = n.start()
	}
	if !push(starts, negStart, "") {
		return "", false, false
	}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		if accepts(n) {
			return n.word, true, true
		}
	next:
		for _, b := range alpha {
			succ := make([][]int, len(pos))
			for i, s := range n.pos {
				succ[i] = sorted(pos[i].moves(pos[i].closure(map[int]bool{s: true}), b))
				if len(succ[i]) == 0 {
					continue next // an = side automaton is dead
				}
			}
			ns := make([]map[int]bool, len(neg))
			for i, set := range n.neg {
				ns[i] = neg[i].step(set, b)
			}
			if !push(succ, ns, n.word+string([]byte{b})) {
				return "", false, false
			}
		}
	}
	return "", false, true
}

// alphabet returns one byte for each class of bytes the automata can tell
// apart. Line feeds are never in a value.
func alphabet(ns []*nfa) []byte {
	named := map[byte]bool{'/': true}
	for _, n := range ns {
		for _, es := range n.edges {
			for _, e := range es {
				if e.lo == e.hi {
					named[e.lo] = true
				}
			}
		}
	}
	delete(named, '\n')
	var out []byte
	for b := range named {
		out = append(out, b)
	}
	for b := range 256 {
		if !named[byte(b)] && b != '\n' {
			out = append(out, byte(b))
			break
		}
	}
	slices.Sort(out)
	return out
}

// UsesTilde reports whether a filter has a `path` value starting with `~`,
// which needs the home directory.
func (e Env) UsesTilde(f Filter) bool {
	for _, c := range f.Constraints {
		if e.TypeOf(c.Name) == Path && slices.ContainsFunc(c.Value.Items, tilde) {
			return true
		}
	}
	return false
}
