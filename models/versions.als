/*
 * spec/memo.md Versions 1, against the `version` row of Store problems.
 *
 * A version is a pair of small numbers, or missing. An implementation
 * supports a set of versions (Versions 1). One version covers the
 * memo specification and its encodings (txtar Versions).
 */
module versions

sig Store { major, minor: lone Int }
one sig Impl { supports: Int -> Int }
fact smallVersions {
  all s: Store | (some s.major iff some s.minor) and s.(major + minor) in 0 + 1 + 2
  Impl.supports in (0 + 1 + 2) -> (0 + 1 + 2)
}

pred missing[s: Store] { no s.major }
pred supported[s: Store] { some s.major and s.major -> s.minor in Impl.supports }

// Reading A, Versions 1: "It rejects a store whose version it doesn't
// support". A missing version is none it supports.
pred leftOutA[s: Store] { not supported[s] }
// Reading B, by the problem's row: "The version of the store is
// missing, isn't of the form `MAJOR.MINOR`, or is one the
// implementation doesn't support". Omitted: "The store." Every version
// here has the form.
pred leftOutB[s: Store] { missing[s] or not supported[s] }

// The two readings agree.
assert versionProblemReadingsAgree {
  all s: Store | leftOutA[s] iff leftOutB[s]
}
check versionProblemReadingsAgree for 3 but 1 Store, 4 int
