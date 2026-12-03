/*
 * spec/memo.md Listings 3, against Output requirements 3 (Determinism).
 *
 * Memos have distinct places in store order (store model, Memo order);
 * each filter belongs to one memo; a filter names listing lines.
 */
module listings

sig LMemo { rank: one Int, lfs: set LFilter }
sig LFilter { names: set Line, frank: one Int }  // frank: place among the filters of its memo (Pragmas 1)
sig Line {}

fact listingSetup {
  all disj m1, m2: LMemo | m1.rank != m2.rank
  all f: LFilter | one lfs.f
  all m: LMemo | all disj f, g: m.lfs | f.frank != g.frank
}
fun memoOf[f: LFilter]: LMemo { lfs.f }
pred filterBefore[f, g: LFilter] {
  memoOf[f].rank < memoOf[g].rank or (memoOf[f] = memoOf[g] and f.frank < g.frank)
}
fun firstFilters[l: Line]: set LFilter {
  { f: names.l | no g: names.l | filterBefore[g, f] }
}

// Two lines first named by different filters are ordered by those
// filters. Without the order of filters in Listings 3, two filters of
// one memo would tie.
assert listingOrderIsDetermined {
  all disj l1, l2: Line | (some names.l1 and some names.l2) implies
    (firstFilters[l1] = firstFilters[l2]
     or filterBefore[firstFilters[l1], firstFilters[l2]]
     or filterBefore[firstFilters[l2], firstFilters[l1]])
}
check listingOrderIsDetermined for 3
