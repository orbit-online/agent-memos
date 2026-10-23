/*
 * Instances of order.als for the Go implementation to answer: R holds
 * the order Order 4 prints (`final`). `export` turns them into
 * conformance/alloy.
 */
module instances/order
open order

one sig R { fin: set Ord }
fact { R.fin = { x: Ord | final[x] } }

run plain { some R.fin } for 4 but exactly 3 Block, exactly 6 Ord, 5 int
run pragmas { some afterP + beforeP } for 4 but exactly 3 Block, exactly 6 Ord, 5 int
run hidden { some h: Hidden | some prec.h & Block and some h.prec & Block } for 4 but exactly 3 Block, exactly 6 Ord, 5 int
run cycle { some m: Memo | m in m.^prec } for 4 but exactly 3 Block, exactly 6 Ord, 5 int
run scopes { some broader and #Sc > 1 } for 4 but exactly 3 Block, exactly 6 Ord, 5 int
run plain4 { some R.fin } for 4 but exactly 4 Block, exactly 24 Ord, 6 int
run pragmas4 { some afterP + beforeP and some broader } for 4 but exactly 4 Block, exactly 24 Ord, 6 int
run hidden4 { some h: Hidden | some prec.h & Block and some h.prec & Block } for 4 but exactly 4 Block, exactly 24 Ord, 6 int
run cycle4 { some m: Memo | m in m.^prec and #Sc > 1 } for 4 but exactly 4 Block, exactly 24 Ord, 6 int
