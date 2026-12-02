package output

import (
	"github.com/orbit-online/agent-memos/store"
)

// block is one memo's instructions in a get answer.
type block struct {
	e     *store.Entry
	scope Scope
	group int // index into the answer's scope groups
	text  string
}

// group is a set of blocks with the same scope.
type group struct {
	scope Scope // as its earliest memo spells it
	rank  int   // store rank of its earliest memo
	pre   int   // place in the tree's pre-order
}

// groups puts blocks with the same scope into one group, numbered in
// store order, and ranks the groups by the tree's pre-order (Order 2).
func groups(blocks []*block) []*group {
	var gs []*group
	for _, b := range blocks { // blocks are in store order
		b.group = -1
		for i, g := range gs {
			if Same(b.scope, g.scope) {
				b.group = i
				break
			}
		}
		if b.group < 0 {
			b.group = len(gs)
			gs = append(gs, &group{scope: b.scope, rank: b.e.Rank})
		}
	}
	parent := make([]int, len(gs))
	children := map[int][]int{} // -1 is the root above general
	for i, g := range gs {
		var cands []int
		for j, h := range gs {
			if i != j && Narrower(g.scope, h.scope) {
				cands = append(cands, j)
			}
		}
		parent[i] = -1
		for _, j := range cands { // in store order: the first that qualifies wins
			minimal := true
			for _, k := range cands {
				if k != j && Narrower(gs[k].scope, gs[j].scope) {
					minimal = false
					break
				}
			}
			if minimal {
				parent[i] = j
				break
			}
		}
		children[parent[i]] = append(children[parent[i]], i)
	}
	n := 0
	var walk func(int)
	walk = func(p int) {
		for _, c := range children[p] { // siblings in store order
			gs[c].pre = n
			n++
			walk(c)
		}
	}
	walk(-1)
	return gs
}

// order prints blocks as Order 1 to 3 specify, following the informative
// Order procedure in spec/memo.md.
func order(set *store.Set, blocks []*block, gs []*group) []*block {
	comp, _ := set.Components()
	edges := set.Edges()
	in := map[*store.Entry]*block{}
	for _, b := range blocks {
		in[b.e] = b
	}
	// after[a] are the result's blocks ordered after a: reachable, in
	// another component.
	after := map[*block][]*block{}
	waits := map[*block]int{}
	away := map[*block]int{}
	for _, a := range blocks {
		seen := map[*store.Entry]bool{a.e: true}
		stack := []*store.Entry{a.e}
		for len(stack) > 0 {
			x := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, y := range edges[x] {
				if seen[y] {
					continue
				}
				seen[y] = true
				stack = append(stack, y)
				if b, ok := in[y]; ok && comp[y] != comp[a.e] {
					after[a] = append(after[a], b)
					waits[b]++
					if b.group != a.group {
						away[b]++
					}
				}
			}
		}
	}
	printed := map[*block]bool{}
	var out []*block
	current := -1
	for len(out) < len(blocks) {
		blocked := map[int]bool{}
		for _, b := range blocks {
			if !printed[b] && away[b] > 0 {
				blocked[b.group] = true
			}
		}
		var next *block
		less := func(a, b *block) bool {
			ka := [2]bool{a.group != current, blocked[a.group]}
			kb := [2]bool{b.group != current, blocked[b.group]}
			for i := range 2 {
				if ka[i] != kb[i] {
					return !ka[i]
				}
			}
			if gs[a.group].pre != gs[b.group].pre {
				return gs[a.group].pre < gs[b.group].pre
			}
			return a.e.Rank < b.e.Rank
		}
		for _, b := range blocks {
			if !printed[b] && waits[b] == 0 && (next == nil || less(b, next)) {
				next = b
			}
		}
		printed[next] = true
		out = append(out, next)
		current = next.group
		for _, b := range after[next] {
			waits[b]--
			if b.group != next.group {
				away[b]--
			}
		}
	}
	return out
}
