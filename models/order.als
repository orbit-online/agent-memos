/*
 * spec/output.md Order 1 to 5, against Requirements 3 and 4.
 *
 * Every block is in the result. Blocks are ranked by store order (store
 * model, Memo order). Scopes are atoms with a strict partial order
 * `broader` (Scope 2; output.als checks that the narrower check is
 * transitive), one atom per scope after Scope 5's sameness.
 *
 * The candidate orders are atoms: each command fixes exactly N! of
 * them over exactly N blocks, all distinct, so they are every
 * permutation. "as few scope lines as possible" (Order 3), "closest to
 * pre-order" (Order 4) and "the earliest by store order" (Order 5) then
 * quantify over all orders.
 *
 * Symmetry: store order is `util/ordering` over blocks, and the order
 * atoms are themselves kept in lexicographic order, so the solver sees
 * each answer once instead of once per relabelling. The counts Order 3
 * and 4 compare (`counts`) are only loaded by the commands that need
 * them.
 */
module order
open util/ordering[Block] as bo
open util/ordering[Ord] as oo

sig Sc { broader: set Sc }
sig Block { scope: one Sc, afterP, beforeP: set Block }
sig Ord { o: seq Block, nlines, ninv: one Int }

// A block's place in store order (store model, Memo order).
fun rank[b: Block]: Int { #bo/prevs[b] }

fact setup {
  // Scope 2: narrower is a strict partial order on distinct scopes
  no iden & broader
  broader.broader in broader
  // the answer's scopes
  Sc = Block.scope
  // every order is a permutation, and no two are the same
  all x: Ord | x.o.elems = Block and not x.o.hasDups and #x.o = #Block
  all disj x, y: Ord | x.o != y.o
  // the order atoms in lexicographic order
  all x: Ord - oo/last | earlier[x, oo/next[x]]
}

fun pos[x: Ord, b: Block]: Int { x.o.idxOf[b] }

// Order 1: "A memo with an `after` pragma X is ordered after the memo X
// refers to ... A memo with a `before` pragma X is ordered before the
// memo X refers to." `prec` holds X->A when X has to come before A.
fun prec: Block -> Block { ~afterP + beforeP }
// Order 2: "Memos ordered both before and after each other by 1,
// directly or through other memos, form a cycle. 1 sets no order among
// the memos of a cycle. Their pragmas toward memos outside it still
// apply."
pred inCycle[a, b: Block] { a -> b in ^prec and b -> a in ^prec }
pred allowed[x: Ord] {
  all a, b: Block | a -> b in prec and not inCycle[a, b] implies pos[x, a] < pos[x, b]
}

// Layout 3: a scope line before the first block and before every block
// whose scope differs from the previous block's.
fun lines[x: Ord]: Int {
  add[1, #{ i: x.o.inds - 0 | x.o[i].scope != x.o[sub[i, 1]].scope }]
}
// Order 3: "Among the orders 1 allows, the output has as few scope
// lines as possible."
fun allowedOrds: set Ord { { x: Ord | allowed[x] } }
fun o3: set Ord { { x: allowedOrds | x.nlines = min[allowedOrds.nlines] } }

// Order 4: "A scope's place in store order is that of its earliest
// memo. `general` is the root. The candidate parents of a scope are the
// other scopes in the answer that it is narrower than (Scope 2). Its
// parent is a candidate that no other candidate is narrower than. When
// several candidates qualify, the parent is the one earliest in store
// order. Siblings are ordered by store order."
fun place[s: Sc]: Block { bo/min[scope.s] }
pred placedBefore[s, t: Sc] { bo/lt[place[s], place[t]] }
fun narrowest[s: Sc]: set Sc { { t: s.broader | no u: s.broader | t in u.broader } }
fun par: Sc -> Sc {
  { s, t: Sc | t in narrowest[s] and no u: narrowest[s] - t | placedBefore[u, t] }
}
// Pre-order over the tree: "a scope, then everything below it, then its
// next sibling".
pred preBefore[s, t: Sc] {
  s != t and (s in t.^par or
    some a: s.*par, b: t.*par | a != b and a.par = b.par and placedBefore[a, b])
}
// "An order is closer to pre-order the fewer pairs of blocks it has in
// the opposite order to pre-order."
fun inversions[x: Ord]: Int {
  #{ i, j: x.o.inds | i < j and preBefore[x.o[j].scope, x.o[i].scope] }
}
fun o4: set Ord { { x: o3 | x.ninv = min[o3.ninv] } }

// Order 5: "of the orders 1 to 4 allow, the output uses the earliest by
// store order, comparing block by block from the first."
pred earlier[x, y: Ord] {
  some i: x.o.inds |
    (all k: x.o.inds | k < i implies x.o[k] = y.o[k]) and bo/lt[x.o[i], y.o[i]]
}
pred final[x: Ord] { x in o4 and no y: o4 | earlier[y, x] }

// The counts each order is compared by, computed once per order. Only
// the commands that use `final` load them.
pred counts { all x: Ord | x.nlines = lines[x] and x.ninv = inversions[x] }

pred noPragmas { no afterP and no beforeP }

// ---------------------------------------------------------------------

// Order 2: "A cycle is not an error." Some order is always allowed.
assert someOrderAllowed { some x: Ord | allowed[x] }
check someOrderAllowed for 4 but exactly 3 Block, exactly 6 Ord, 5 int
// Requirements 3 (Determinism): Order 1 to 5 pick one order.
assert oneFinalOrder { counts implies one x: Ord | final[x] }
check oneFinalOrder for 4 but exactly 3 Block, exactly 6 Ord, 5 int
// Order 5: "The order is stable over the store order". With no pragmas
// and one scope, the output is the store order.
assert stableWithOneScope {
  (counts and noPragmas and one Sc) implies (all x: Ord | final[x] implies all b: Block | pos[x, b] = rank[b])
}
check stableWithOneScope for 4 but exactly 3 Block, exactly 6 Ord, 5 int

// Requirements 4 (Document shape): "Blocks that share a scope are
// grouped under one scope line." Without pragmas, each scope gets one
// line.
assert shapeGroupsScopes {
  (counts and noPragmas) implies (all x: Ord | final[x] implies lines[x] = #Sc)
}
check shapeGroupsScopes for 4 but exactly 3 Block, exactly 6 Ord, 5 int

// Requirements 4: "The scopes form a tree of broader and narrower ones.
// Unless pragmas order them otherwise, the output is ordered by that
// tree, the way subsections follow their section. ... (Order 3 to 5.)"
// Without pragmas, a block comes after every block whose scope is an
// ancestor of its own in the tree, and a scope's subtree is contiguous.
// The old promise, after every broader scope, failed for a scope under
// two scopes that aren't narrower than each other (`activity=coding
// language=go` under `language=go` and `activity=coding`).
fun subtree[s: Sc]: set Block { scope.{ t: Sc | s in t.*par } }
pred followsTree[x: Ord] {
  all a, b: Block | b.scope in a.scope.^par implies pos[x, b] < pos[x, a]
  all s: Sc, a, c: subtree[s], b: Block |
    (pos[x, a] < pos[x, b] and pos[x, b] < pos[x, c]) implies b in subtree[s]
}
assert shapeFollowsTree {
  (counts and noPragmas) implies (all x: Ord | final[x] implies followsTree[x])
}
check shapeFollowsTree for 4 but exactly 3 Block, exactly 6 Ord, 5 int

// Requirements 4: "Apart from that, memos are printed in store order
// (store model, Memo order)." Without pragmas, blocks that share a scope
// keep their store order.
assert sameScopeKeepsStoreOrder {
  (counts and noPragmas) implies (all x: Ord | final[x] implies
    (all a, b: Block | a.scope = b.scope and bo/lt[a, b] implies pos[x, a] < pos[x, b]))
}
check sameScopeKeepsStoreOrder for 4 but exactly 3 Block, exactly 6 Ord, 5 int

// Order 3 works among the orders 1 allows: a pragma can split a scope's
// blocks and cost a scope line. An instance where the output has more
// scope lines than the answer has scopes.
pred pragmaCostsALine {
  counts and some x: Ord | final[x] and lines[x] > #Sc
}
run pragmaCostsALine for 4 but exactly 3 Block, exactly 6 Ord, 5 int expect 1
