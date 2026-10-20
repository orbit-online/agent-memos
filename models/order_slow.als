// SLOW: models/check runs this only with --slow.
/*
 * order.als's checks over four blocks and all 24 orders. Minutes to
 * hours, where order.als's three blocks take seconds.
 */
module order_slow
open order

// Order 2: "A cycle is not an error." Some order is always allowed.
assert someOrderAllowed4 { some x: Ord | allowed[x] }
check someOrderAllowed4 for 4 but exactly 4 Block, exactly 24 Ord, 6 int

// Requirements 3 (Determinism): Order 1 to 5 pick one order.
assert oneFinalOrder4 { one x: Ord | final[x] }
check oneFinalOrder4 for 4 but exactly 4 Block, exactly 24 Ord, 6 int

// Requirements 4: "Blocks that share a scope sit together under one
// scope line." Without pragmas, each scope gets one line.
assert shapeGroupsScopes4 {
  noPragmas implies (all x: Ord | final[x] implies lines[x] = #Sc)
}
check shapeGroupsScopes4 for 4 but exactly 4 Block, exactly 24 Ord, 6 int
