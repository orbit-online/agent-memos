/*
 * spec/output.md Listings 3, against Requirements 3 (Determinism).
 *
 * Memos have distinct places in store order (store model, Memo order);
 * each filter belongs to one memo; a filter names listing lines.
 */
module listings

// Listings 3: "Lines come in store order (store model, Memo order) of
// the first listed filter that names them. Lines first named by the
// same filter follow the order of its constraints, then the order of a
// set's members." Requirements 3 (Determinism): "The same call over the
// same stores in the same store order prints the same bytes."
//
// Store order orders memos (store model, Memo order). A memo's filters
// have an order of their own (store model, Pragmas 1), which Listings 3
// doesn't name.

sig LMemo { rank: one Int, lfs: set LFilter }
sig LFilter { names: set Line }
sig Line {}

fact listingSetup {
  all disj m1, m2: LMemo | m1.rank != m2.rank
  all f: LFilter | one lfs.f
}
fun memoOf[f: LFilter]: LMemo { lfs.f }
fun storePos[f: LFilter]: Int { memoOf[f].rank }
// "the first listed filter that names" a line, by store order
fun firstFilters[l: Line]: set LFilter {
  { f: names.l | no g: names.l | storePos[g] < storePos[f] }
}

// KNOWN: two filters of one memo have the same place in store order, so
// Listings 3 orders neither the lines they first name nor which of them
// names a line first.
assert listingOrderIsDetermined {
  all disj l1, l2: Line | (some names.l1 and some names.l2) implies
    (some firstFilters[l1] & firstFilters[l2]
     or storePos[firstFilters[l1]] != storePos[firstFilters[l2]])
}
check listingOrderIsDetermined for 3 expect 1
