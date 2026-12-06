/*
 * spec/memo.md: which stores are omitted (Store problems,
 * `duplicate-store`). spec/encodings/txtar.md: deduced aliases
 * (`store/imports` 1 to 3), and memo references (Memo references).
 */
// RENDER: L=a At=@ Dot=. Sl=/
// HIDE: Ch L At Dot Sl
module store_model

// `leftOut` omits the earlier of two stores with one name (Store
// problems, `duplicate-store`). A store without a name (`store`) or with
// a `version` problem is omitted as a whole.

sig SName {}
sig LStore { rank: one Int, sname: lone SName, versionBroken: lone LStore }
fact {
  all disj s, t: LStore | s.rank != t.rank
  all s: LStore | s.versionBroken in s
}

pred leftOut[out: set LStore] {
  all s: LStore | s in out iff
    (some s.versionBroken or no s.sname
     or some t: LStore - out | t.rank > s.rank and some s.sname and t.sname = s.sname)
}

// Whether a store is omitted depends on which later stores are, so
// `leftOut` must not have two answers
assert leftOutIsUnique {
  all o1, o2: set LStore | leftOut[o1] and leftOut[o2] implies o1 = o2
}
check leftOutIsUnique for 5

// Store problems, `duplicate-store`: no two stores left share a name
assert oneStorePerName {
  all out: set LStore | leftOut[out] implies
    (all disj s, t: LStore - out | some s.sname implies s.sname != t.sname)
}
check oneStorePerName for 5

// Store problems, `duplicate-store`: of the stores with one name that
// aren't omitted as a whole, the last one stays
assert lastStoreStays {
  all out: set LStore, s: LStore | leftOut[out] and no s.versionBroken and some s.sname
    and (no t: LStore | t.rank > s.rank and no t.versionBroken and t.sname = s.sname)
    implies s not in out
}
check lastStoreStays for 5

// Not vacuous: `leftOut` has an answer that keeps a later store and
// leaves out an earlier one with the same name
run laterKeptEarlierLeftOut {
  some out: set LStore, s, t: LStore | leftOut[out] and s.rank < t.rank
    and some s.sname and s.sname = t.sname and s in out and t not in out
} for 5 expect 1

// txtar `store/imports` 1 to 3. Names (store model Name) are byte
// classes: a letter (any byte Name allows but `.`, `/` and `@`), `@`,
// `.` and `/`.

abstract sig Ch {}
one sig L, At, Dot, Sl extends Ch {}
sig SNameText { t: seq Ch }
fact { all n: SNameText | some n.t }

fun aliasStart[s: seq Ch]: Int {
  (some s.Sl) implies add[max[s.Sl], 1] else 0
}
fun aliasEnd[s: seq Ch]: Int {
  let a = aliasStart[s], dots = { k: s.inds | k >= a and s[k] = Dot } |
    (some dots) implies min[dots] else #s
}
fun deducedAlias[s: seq Ch]: seq Ch {
  (aliasEnd[s] > aliasStart[s]) implies s.subseq[aliasStart[s], sub[aliasEnd[s], 1]] else none -> none
}
pred brokenImport[s: seq Ch] { no deducedAlias[s] or deducedAlias[s][0] = At }

// txtar.md, `store/imports` 1: the examples, every run of letters one
// letter
assert deducedAliasExamples {
  all n: SNameText {
    n.t = (0 -> L + 1 -> Dot + 2 -> L + 3 -> Sl + 4 -> L + 5 -> Sl + 6 -> L + 7 -> Dot + 8 -> L)
      implies deducedAlias[n.t] = (0 -> L)
    n.t = (0 -> L + 1 -> Dot + 2 -> L + 3 -> Dot + 4 -> L) implies deducedAlias[n.t] = (0 -> L)
  }
}
check deducedAliasExamples for 2 but 9 seq, 5 int

// txtar.md, `store/imports` 2: Name allows names whose deduced alias is
// empty (`.memo`, `a/`)
run emptyDeducedAlias {
  some n: SNameText | no deducedAlias[n.t]
} for 2 but 4 seq, 5 int

// txtar.md, `store/imports` 2 and 3: an alias that isn't broken is
// non-empty, doesn't start with `@` and has no `/` or `.`
assert importAliasUsable {
  all n: SNameText | not brokenImport[n.t] implies
    (some deducedAlias[n.t] and deducedAlias[n.t][0] != At
     and no (Sl + Dot) & deducedAlias[n.t].elems)
}
check importAliasUsable for 2 but 8 seq, 5 int

// An alias is a key (txtar Key-value) or a deduced alias, so it may
// contain `/`; a slug can't (store model Slug).
sig Ref { alias: seq Ch, slug: seq Ch, written: seq Ch }
fact {
  all r: Ref {
    some r.alias and some r.slug
    Sl not in r.slug.elems
    r.written = r.alias.append[(0 -> Sl)].append[r.slug]
  }
}
// txtar Memo references: a written reference splits at its last `/`
// into its alias and its slug
assert referenceReadsBack {
  all r: Ref | #r.alias < 4 and #r.slug < 4 implies
    (let k = max[r.written.Sl] |
      r.written.subseq[0, sub[k, 1]] = r.alias
      and r.written.subseq[add[k, 1], sub[#r.written, 1]] = r.slug)
}
check referenceReadsBack for 2 but 8 seq, 5 int
