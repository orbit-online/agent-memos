package ql

// Globs compile to small NFAs over bytes. Matching runs them directly;
// Overlaps intersects them to decide whether constraints can be satisfied
// together.

type edge struct {
	lo, hi byte // inclusive byte range
	not    byte // with notSet, excluded from the range
	notSet bool
	to     int
}

type nfa struct {
	edges  [][]edge // per state
	eps    [][]int
	accept int
}

func (n *nfa) state() int {
	n.edges = append(n.edges, nil)
	n.eps = append(n.eps, nil)
	return len(n.edges) - 1
}

func (n *nfa) add(from int, e edge) { n.edges[from] = append(n.edges[from], e) }

func lit(b byte, to int) edge  { return edge{lo: b, hi: b, to: to} }
func anyB(to int) edge         { return edge{lo: 0, hi: 255, to: to} }
func noSlash(to int) edge      { return edge{lo: 0, hi: 255, not: '/', notSet: true, to: to} }
func (e edge) has(b byte) bool { return b >= e.lo && b <= e.hi && !(e.notSet && b == e.not) }

// compileGlob builds the NFA for an item under type t's glob rules. The
// item's literal bytes match themselves.
func compileGlob(it Item, t Type) *nfa {
	n := &nfa{}
	cur := n.state()
	s := it.Bytes
	star := func(i int) bool { return i < len(s) && s[i] == '*' && it.special(i) }
	for i := 0; i < len(s); i++ {
		c := s[i]
		if t == Path && c == '/' && star(i+1) && star(i+2) {
			switch {
			case i+3 == len(s): // trailing /**: the directory itself, or anything inside
				next, loop := n.state(), n.state()
				if i == 0 { // /** alone: the directory is /
					n.add(cur, lit('/', loop))
				} else {
					n.eps[cur] = append(n.eps[cur], next)
					n.add(cur, lit('/', loop))
				}
				n.add(loop, anyB(loop))
				n.eps[loop] = append(n.eps[loop], next)
				cur = next
				i += 2
				continue
			case s[i+3] == '/': // /**/: zero or more directories
				mid, inner, next := n.state(), n.state(), n.state()
				n.add(cur, lit('/', mid))
				n.eps[mid] = append(n.eps[mid], next)
				n.add(mid, anyB(inner))
				n.add(inner, anyB(inner))
				n.add(inner, lit('/', next))
				cur = next
				i += 3
				continue
			}
		}
		if c == '*' && it.special(i) && i > 0 && s[i-1] == '*' && it.special(i-1) {
			continue // a run of * matches what one does
		}
		next := n.state()
		switch {
		case c == '*' && it.special(i):
			loop := cur
			if t == Path {
				n.add(loop, noSlash(loop))
			} else {
				n.add(loop, anyB(loop))
			}
			n.eps[cur] = append(n.eps[cur], next)
		case c == '?' && it.special(i):
			if t == Path {
				n.add(cur, noSlash(next))
			} else {
				n.add(cur, anyB(next))
			}
		default:
			n.add(cur, lit(c, next))
		}
		cur = next
	}
	n.accept = cur
	return n
}

func (n *nfa) closure(set map[int]bool) map[int]bool {
	stack := make([]int, 0, len(set))
	for s := range set {
		stack = append(stack, s)
	}
	for len(stack) > 0 {
		s := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, t := range n.eps[s] {
			if !set[t] {
				set[t] = true
				stack = append(stack, t)
			}
		}
	}
	return set
}

func (n *nfa) start() map[int]bool { return n.closure(map[int]bool{0: true}) }

// moves returns the states b edges lead to from set, before ε edges.
func (n *nfa) moves(set map[int]bool, b byte) map[int]bool {
	next := map[int]bool{}
	for s := range set {
		for _, e := range n.edges[s] {
			if e.has(b) {
				next[e.to] = true
			}
		}
	}
	return next
}

func (n *nfa) step(set map[int]bool, b byte) map[int]bool { return n.closure(n.moves(set, b)) }

func (n *nfa) match(s string) bool {
	set := n.start()
	for i := 0; i < len(s) && len(set) > 0; i++ {
		set = n.step(set, s[i])
	}
	return set[n.accept]
}

// matchItem reports whether the concrete value v matches item it of type
// t: by glob when it is one, otherwise by the type's equality.
func matchItem(it Item, t Type, v string) bool {
	if it.IsGlob() {
		return compileGlob(it, t).match(v)
	}
	if t.Ordered() {
		r, ok := compare(t, it.Bytes, v)
		return ok && r == 0
	}
	return it.Bytes == v
}
