/*
 * order.als's checks over four blocks and all 24 orders.
 */
module order4
open order

// store model Pragmas 2: ordered before only when "the other isn't
// placed before it in the same way". Some order is always allowed.
assert someOrderAllowed4 { some x: Ord | allowed[x] }
check someOrderAllowed4 for 4 but exactly 4 Block, exactly 24 Ord, 6 int

// Output requirements 3 (Determinism): Order 1 to 3 pick one order.
assert oneFinalOrder4 { one x: Ord | final[x] }
check oneFinalOrder4 for 4 but exactly 4 Block, exactly 24 Ord, 6 int

// Output requirements 4: "Blocks that share a scope are grouped under
// one scope line." Without pragmas, each scope gets one line.
assert shapeGroupsScopes4 {
  noPragmas implies (all x: Ord | final[x] implies lines[x] = #Sc)
}
check shapeGroupsScopes4 for 4 but exactly 4 Block, exactly 24 Ord, 6 int

// The setup is satisfiable at four blocks: the checks above don't hold
// vacuously.
pred fourBlockAnswer { some x: Ord | final[x] }
run fourBlockAnswer for 4 but exactly 4 Block, exactly 24 Ord, 6 int expect 1

// Output requirements 4's tree shape, over four blocks (order.als
// shapeFollowsTree).
assert shapeFollowsTree4 {
  noPragmas implies (all x: Ord | final[x] implies followsTree[x])
}
check shapeFollowsTree4 for 4 but exactly 4 Block, exactly 24 Ord, 6 int

// The procedure's guarantees over four blocks (order.als
// optimumWithoutCrossScope and oneLinePerScope).
assert optimumWithoutCrossScope4 {
  (counts and no scopeOrd) implies (all x: Ord | final[x] iff optimum[x])
}
check optimumWithoutCrossScope4 for 4 but exactly 4 Block, exactly 24 Ord, 6 int
assert oneLinePerScope4 {
  no iden & ^scopeOrd implies (all x: Ord | final[x] implies lines[x] = #Sc)
}
check oneLinePerScope4 for 4 but exactly 4 Block, exactly 24 Ord, 6 int
