/*
 * order.als's checks over four blocks and all 24 orders.
 */
module order4
open order

// Order 2: "A cycle is not an error." Some order is always allowed.
assert someOrderAllowed4 { some x: Ord | allowed[x] }
check someOrderAllowed4 for 4 but exactly 4 Block, exactly 24 Ord, 6 int

// Requirements 3 (Determinism): Order 1 to 5 pick one order.
assert oneFinalOrder4 { counts implies one x: Ord | final[x] }
check oneFinalOrder4 for 4 but exactly 4 Block, exactly 24 Ord, 6 int

// Requirements 4: "Blocks that share a scope sit together under one
// scope line." Without pragmas, each scope gets one line.
assert shapeGroupsScopes4 {
  (counts and noPragmas) implies (all x: Ord | final[x] implies lines[x] = #Sc)
}
check shapeGroupsScopes4 for 4 but exactly 4 Block, exactly 24 Ord, 6 int

// The setup is satisfiable at four blocks, with counts: the checks
// above don't hold vacuously.
pred fourBlockAnswer { counts and some x: Ord | final[x] }
run fourBlockAnswer for 4 but exactly 4 Block, exactly 24 Ord, 6 int expect 1

// Requirements 4's broader-first, over four blocks (order.als
// shapeBroaderFirst).
// KNOWN: as in order.als.
assert shapeBroaderFirst4 {
  (counts and noPragmas) implies (all x: Ord | final[x] implies
    (all a, b: Block | b.scope in a.scope.broader implies pos[x, b] < pos[x, a]))
}
check shapeBroaderFirst4 for 4 but exactly 4 Block, exactly 24 Ord, 6 int expect 1
