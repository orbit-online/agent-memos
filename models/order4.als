/*
 * order.als's checks over four blocks and all 24 orders.
 */
module order4
open order

// store model Pragmas 2: some order is always allowed
assert someOrderAllowed4 { some x: Ord | allowed[x] }
check someOrderAllowed4 for 4 but exactly 4 Block, exactly 24 Ord, 6 int

// Output requirements 3
assert oneFinalOrder4 { one x: Ord | final[x] }
check oneFinalOrder4 for 4 but exactly 4 Block, exactly 24 Ord, 6 int

// Output requirements 4: without pragmas, one scope line per scope
assert shapeGroupsScopes4 {
  noPragmas implies (all x: Ord | final[x] implies lines[x] = #Sc)
}
check shapeGroupsScopes4 for 4 but exactly 4 Block, exactly 24 Ord, 6 int

// Not vacuous at four blocks.
pred fourBlockAnswer { some x: Ord | final[x] }
run fourBlockAnswer for 4 but exactly 4 Block, exactly 24 Ord, 6 int expect 1

// Output requirements 4: the tree (order.als shapeFollowsTree)
assert shapeFollowsTree4 {
  noPragmas implies (all x: Ord | final[x] implies followsTree[x])
}
check shapeFollowsTree4 for 4 but exactly 4 Block, exactly 24 Ord, 6 int

// order.als optimumWithoutCrossScope, over four blocks
assert optimumWithoutCrossScope4 {
  (counts and no scopeOrd) implies (all x: Ord | final[x] iff optimum[x])
}
check optimumWithoutCrossScope4 for 4 but exactly 4 Block, exactly 24 Ord, 6 int
// order.als oneLinePerScope, over four blocks
assert oneLinePerScope4 {
  no iden & ^scopeOrd implies (all x: Ord | final[x] implies lines[x] = #Sc)
}
check oneLinePerScope4 for 4 but exactly 4 Block, exactly 24 Ord, 6 int
