/*
 * spec/memo.md Order 1 to 3, against Output requirements 3 and 4.
 *
 * Blocks are the memos in the result; `Hidden` memos are the memos
 * outside the result, neither absent nor omitted, which order only
 * through store model Pragmas 2.
 * Blocks are ranked by store order (store model, Memo order). Scopes are
 * atoms with a strict partial order `broader` (Scope 2; output.als checks
 * that the narrower check is transitive), one atom per scope after
 * Scope 3's sameness.
 *
 * The candidate orders are atoms: each command fixes exactly N! of
 * them over exactly N blocks, all distinct, so they are every
 * permutation. `final` is the order Order 3's procedure prints.
 * `optimum` is the exact order the spec specified before it (fewest
 * scope lines, then closest to pre-order, then earliest by store
 * order), kept to check that the two agree where no order crosses
 * scopes.
 *
 * Symmetry: store order is `util/ordering` over blocks, and the order
 * atoms are themselves kept in lexicographic order, so the solver sees
 * each answer once instead of once per relabelling. The counts
 * `optimum` compares (`counts`) are only loaded by the commands that
 * need them.
 */
module order
open util/ordering[Block] as bo
open util/ordering[Ord] as oo

sig Sc { broader: set Sc }
abstract sig Memo { afterP, beforeP: set Memo }
sig Block extends Memo { scope: one Sc }
sig Hidden extends Memo {}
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

// store model Pragmas 2: "A memo is **placed before** another when it
// has a `before` pragma referring to the other, or the other has an
// `after` pragma referring to it." `prec` holds X->A when X is placed
// before A.
fun prec: Memo -> Memo { ~afterP + beforeP }
// store model Pragmas 2: "A memo is **ordered before** another when it
// is placed before the other, directly or through other memos, and the
// other isn't placed before it in the same way. Memos placed before
// each other in that way form a **cycle**."
// Order 1: "When a memo is ordered before another (Pragmas 2) and both
// are in the result, the memo is printed before the other."
fun ord: Block -> Block { { a, b: Block | a -> b in ^prec and b -> a not in ^prec } }
pred allowed[x: Ord] { all a, b: Block | a -> b in ord implies pos[x, a] < pos[x, b] }

// Layout 3: a scope line before the first block and before every block
// whose scope differs from the previous block's.
fun lines[x: Ord]: Int {
  add[1, #{ i: x.o.inds - 0 | x.o[i].scope != x.o[sub[i, 1]].scope }]
}
// Order 2: "The scopes in the answer form a tree. `general` is the
// root. The place of a scope in store order is that of its earliest
// memo (Memo order). The candidate parents of a scope are the other
// scopes in the answer that it is narrower than (Scope 2). Its parent
// is a candidate that no other candidate is narrower than. When several
// candidates qualify, the parent is the one earliest in store order.
// Siblings are ordered by store order."
fun place[s: Sc]: Block { bo/min[scope.s] }
pred placedBefore[s, t: Sc] { bo/lt[place[s], place[t]] }
fun narrowest[s: Sc]: set Sc { { t: s.broader | no u: s.broader | t in u.broader } }
fun par: Sc -> Sc {
  { s, t: Sc | t in narrowest[s] and no u: narrowest[s] - t | placedBefore[u, t] }
}
// "The tree is read in pre-order: a scope, then everything below it,
// then its next sibling."
pred preBefore[s, t: Sc] {
  s != t and (s in t.^par or
    some a: s.*par, b: t.*par | a != b and a.par = b.par and placedBefore[a, b])
}
// Order 3: "A block **waits on** another block that is ordered before it
// and not yet printed. A block is **available** when it waits on no
// block. The **current scope** is the scope of the block printed last.
// Before the first block there is no current scope. The next block is
// the earliest available block, in store order, of the current scope.
// When the current scope has none, the next block is the earliest
// available block of the first scope in pre-order that has an available
// block and no block that waits on a block of another scope. When no
// scope qualifies, it is the earliest available block of the first
// scope in pre-order that has an available block."
// At step i the blocks before position i are printed.
fun printed[x: Ord, i: Int]: set Block { { k: x.o.inds | k < i }.(x.o) }
fun available[x: Ord, i: Int]: set Block {
  { b: Block - printed[x, i] | ord.b in printed[x, i] }
}
fun current[x: Ord, i: Int]: set Sc { i = 0 => none else x.o[sub[i, 1]].scope }
fun waiting[x: Ord, i: Int]: set Sc {
  { s: Sc | some b: scope.s - printed[x, i] |
      some a: ord.b - printed[x, i] | a.scope != s }
}
// a is chosen over b at step i.
pred chosenOver[x: Ord, i: Int, a, b: Block] {
  let c = current[x, i], w = waiting[x, i] |
    (a.scope in c and b.scope not in c) or
    ((a.scope in c iff b.scope in c) and (
      (a.scope not in w and b.scope in w) or
      ((a.scope in w iff b.scope in w) and (
        preBefore[a.scope, b.scope] or
        (a.scope = b.scope and bo/lt[a, b])))))
}
pred final[x: Ord] {
  all i: x.o.inds | x.o[i] in available[x, i] and
    no b: available[x, i] - x.o[i] | chosenOver[x, i, b, x.o[i]]
}

// The exact order the spec specified before the procedure. "Among the
// orders 1 allows, the output has as few scope lines as possible."
fun allowedOrds: set Ord { { x: Ord | allowed[x] } }
fun fewestLines: set Ord { { x: allowedOrds | x.nlines = min[allowedOrds.nlines] } }
// "An order is closer to pre-order the fewer pairs of blocks it has in
// the opposite order to pre-order."
fun inversions[x: Ord]: Int {
  #{ i, j: x.o.inds | i < j and preBefore[x.o[j].scope, x.o[i].scope] }
}
fun closest: set Ord { { x: fewestLines | x.ninv = min[fewestLines.ninv] } }
// "the output uses the earliest by store order, comparing block by
// block from the first."
pred earlier[x, y: Ord] {
  some i: x.o.inds |
    (all k: x.o.inds | k < i implies x.o[k] = y.o[k]) and bo/lt[x.o[i], y.o[i]]
}
pred optimum[x: Ord] { x in closest and no y: closest | earlier[y, x] }

// The counts `optimum` compares, computed once per order. Only the
// commands that use `optimum` load them.
pred counts { all x: Ord | x.nlines = lines[x] and x.ninv = inversions[x] }

pred noPragmas { no afterP and no beforeP }
// Orders between blocks of different scopes, lifted to their scopes.
fun scopeOrd: Sc -> Sc { { s, t: Sc | s != t and some a: scope.s, b: scope.t | a -> b in ord } }

// ---------------------------------------------------------------------

// store model Pragmas 2: ordered before only when "the other isn't
// placed before it in the same way". Some order is always allowed.
assert someOrderAllowed { some x: Ord | allowed[x] }
check someOrderAllowed for 4 but exactly 3 Block, exactly 6 Ord, 5 int
// Output requirements 3 (Determinism): Order 1 to 3 pick one order.
assert oneFinalOrder { one x: Ord | final[x] }
check oneFinalOrder for 4 but exactly 3 Block, exactly 6 Ord, 5 int
// Order 3's procedure prints an order 1 allows.
assert finalIsAllowed { all x: Ord | final[x] implies allowed[x] }
check finalIsAllowed for 4 but exactly 3 Block, exactly 6 Ord, 5 int
// store model Pragmas 2: ordered before when "placed before the other,
// directly or through other memos, and the other isn't placed before it
// in the same way". Two blocks joined by pragmas through any memos, a
// cycle included, keep their order unless they are in one cycle.
assert orderIsTransitive {
  all x: Ord, a, c: Block, m: Memo |
    (final[x] and a -> m in ^prec and m -> c in ^prec and c -> a not in ^prec)
      implies pos[x, a] < pos[x, c]
}
check orderIsTransitive for 4 but exactly 3 Block, exactly 6 Ord, 5 int
// Order 3: "earliest available block, in store order". With no pragmas
// and one scope, the output is the store order.
assert stableWithOneScope {
  (noPragmas and one Sc) implies (all x: Ord | final[x] implies all b: Block | pos[x, b] = rank[b])
}
check stableWithOneScope for 4 but exactly 3 Block, exactly 6 Ord, 5 int

// Output requirements 4 (Document shape): "Blocks that share a scope
// are grouped under one scope line." Without pragmas, each scope gets
// one line.
assert shapeGroupsScopes {
  noPragmas implies (all x: Ord | final[x] implies lines[x] = #Sc)
}
check shapeGroupsScopes for 4 but exactly 3 Block, exactly 6 Ord, 5 int

// Output requirements 4: "The scopes form a tree of broader and
// narrower ones. Unless pragmas order them otherwise, the output is
// ordered by that tree, the way subsections follow their section. ...
// (Order 2 and 3.)" Without pragmas, a block comes after every block
// whose scope is an ancestor of its own in the tree, and a scope's
// subtree is contiguous. The old promise, after every broader scope,
// failed for a scope under two scopes that aren't narrower than each
// other (`activity=coding language=go` under `language=go` and
// `activity=coding`).
fun subtree[s: Sc]: set Block { scope.{ t: Sc | s in t.*par } }
pred followsTree[x: Ord] {
  all a, b: Block | b.scope in a.scope.^par implies pos[x, b] < pos[x, a]
  all s: Sc, a, c: subtree[s], b: Block |
    (pos[x, a] < pos[x, b] and pos[x, b] < pos[x, c]) implies b in subtree[s]
}
assert shapeFollowsTree {
  noPragmas implies (all x: Ord | final[x] implies followsTree[x])
}
check shapeFollowsTree for 4 but exactly 3 Block, exactly 6 Ord, 5 int

// Output requirements 4: "Apart from that, memos are printed in store
// order (store model, Memo order)." Without pragmas, blocks that share
// a scope keep their store order.
assert sameScopeKeepsStoreOrder {
  noPragmas implies (all x: Ord | final[x] implies
    (all a, b: Block | a.scope = b.scope and bo/lt[a, b] implies pos[x, a] < pos[x, b]))
}
check sameScopeKeepsStoreOrder for 4 but exactly 3 Block, exactly 6 Ord, 5 int

// The procedure's first guarantee: with no order between blocks of
// different scopes, it prints the exact optimum.
assert optimumWithoutCrossScope {
  (counts and no scopeOrd) implies (all x: Ord | final[x] iff optimum[x])
}
check optimumWithoutCrossScope for 4 but exactly 3 Block, exactly 6 Ord, 5 int

// The second: when the orders between scopes form no cycle among
// scopes, every scope gets one scope line.
assert oneLinePerScope {
  no iden & ^scopeOrd implies (all x: Ord | final[x] implies lines[x] = #Sc)
}
check oneLinePerScope for 4 but exactly 3 Block, exactly 6 Ord, 5 int

// A pragma can split a scope's blocks and cost a scope line. An
// instance where the output has more scope lines than the answer has
// scopes.
pred pragmaCostsALine { some x: Ord | final[x] and lines[x] > #Sc }
run pragmaCostsALine for 4 but exactly 3 Block, exactly 6 Ord, 5 int expect 1
