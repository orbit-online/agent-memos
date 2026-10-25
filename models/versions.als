/*
 * spec/versions.md Reading a store, against its Problems.
 *
 * Versions are pairs of small numbers. An implementation reads memo and
 * encoding versions up to a highest minor per major it supports, and
 * prints one output version, its own (output, Versions 3).
 */
module versions

sig Store {
  memoMajor, memoMinor, outMajor, outMinor, encMajor, encMinor: one Int
}
one sig Impl {
  memoMax: Int -> lone Int,   // major -> highest minor read
  outMajor, outMinor: one Int,
  encMax: Int -> lone Int
}
fact smallVersions {
  all s: Store | s.(memoMajor + memoMinor + outMajor + outMinor + encMajor + encMinor) in 0 + 1 + 2
  Impl.(outMajor + outMinor) in 0 + 1 + 2
  Impl.memoMax in (0 + 1 + 2) -> (0 + 1 + 2)
  Impl.encMax in (0 + 1 + 2) -> (0 + 1 + 2)
}

// Reading a store 1: a memo version or output version "of a major
// version the implementation doesn't support"
pred rule1[s: Store] { s.memoMajor not in Impl.memoMax.Int or s.outMajor != Impl.outMajor }
// 2: "supports only older minor memo versions of the same major"
pred rule2[s: Store] { s.memoMajor in Impl.memoMax.Int and s.memoMinor > Impl.memoMax[s.memoMajor] }
// 3: "prints only an older minor output version"
pred rule3[s: Store] { s.outMajor = Impl.outMajor and s.outMinor > Impl.outMinor }
// 4: "can't read the store's encoding version", "a newer minor encoding
// version too"
pred rule4[s: Store] { s.encMajor not in Impl.encMax.Int or s.encMinor > Impl.encMax[s.encMajor] }

pred rejected[s: Store] { rule1[s] or rule3[s] or rule4[s] }

// Which stores get a `version` problem: 2 ("The store also has a
// `version` problem") and 5 ("A rejected store has a `version`
// problem").
pred versionProblem[s: Store] { rejected[s] or rule2[s] }

// Which stores are left out, reading A: what Reading a store states. 1,
// 3 and 4 reject the store; 2 uses a store with a newer minor memo
// version "unless 1, 3 or 4 rejects it", with a `version` problem.
pred leftOutA[s: Store] { rejected[s] }
// Reading B: by the problem's name. versions.md Problems' `version`
// row: "A version is missing, malformed or unsupported (Reading a
// store)." Omitted: "The store. For a newer minor memo version (Reading
// a store 2): nothing."
pred leftOutB[s: Store] { versionProblem[s] and not (rule2[s] and not rejected[s]) }

// The two readings agree: a store is rejected exactly when the row
// omits it.
assert versionProblemReadingsAgree {
  all s: Store | leftOutA[s] iff leftOutB[s]
}
check versionProblemReadingsAgree for 3 but 1 Store, 4 int
