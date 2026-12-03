/*
 * spec/memo.md: which stores are omitted (Store problems,
 * `duplicate-store`). spec/encodings/txtar.md: deduced aliases
 * (`store/imports` 1 to 3), and memo references (Memo references).
 */
// RENDER: L=a At=@ Dot=. Sl=/
// HIDE: Ch L At Dot Sl
module store_model

// Store problems, `duplicate-store`. The rule refers to itself: whether
// a store is omitted depends on which earlier stores are, so
// `leftOutIsUnique` checks that it has exactly one answer. A store
// without a name (`store`) or with a `version` problem is omitted as a
// whole.

sig SName {}
sig LStore { rank: one Int, sname: lone SName, versionBroken: lone LStore }
fact {
  all disj s, t: LStore | s.rank != t.rank
  all s: LStore | s.versionBroken in s
}

pred leftOut[out: set LStore] {
  all s: LStore | s in out iff
    (some s.versionBroken or no s.sname
     or some t: LStore - out | t.rank < s.rank and some s.sname and t.sname = s.sname)
}

assert leftOutIsUnique {
  all o1, o2: set LStore | leftOut[o1] and leftOut[o2] implies o1 = o2
}
check leftOutIsUnique for 5

// Store problems: of two stores with the same name, the later one is
// omitted, unless the earlier one already is.
assert earlierNameWins {
  all out: set LStore | leftOut[out] implies
    (all disj s, t: LStore - out | some s.sname implies s.sname != t.sname)
}
check earlierNameWins for 5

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

// 1's examples: "`best-practices` for
// `github.com/example/handbook/best-practices.memo`, `foo`
// for `foo.bar.memo`", with every run of letters one letter.
assert deducedAliasExamples {
  all n: SNameText {
    n.t = (0 -> L + 1 -> Dot + 2 -> L + 3 -> Sl + 4 -> L + 5 -> Sl + 6 -> L + 7 -> Dot + 8 -> L)
      implies deducedAlias[n.t] = (0 -> L)
    n.t = (0 -> L + 1 -> Dot + 2 -> L + 3 -> Dot + 4 -> L) implies deducedAlias[n.t] = (0 -> L)
  }
}
check deducedAliasExamples for 2 but 9 seq, 5 int

// Name doesn't keep a deduced alias from being empty: `.memo` and `a/`
// are names, and 2 makes an `import` line of such a name broken.
run emptyDeducedAlias {
  some n: SNameText | no deducedAlias[n.t]
} for 2 but 4 seq, 5 int

// An `import` line that isn't broken has an alias that is one or more
// bytes and doesn't start with `@`, so 3 never applies to it, and the
// alias has no `/` or `.`.
assert importAliasUsable {
  all n: SNameText | not brokenImport[n.t] implies
    (some deducedAlias[n.t] and deducedAlias[n.t][0] != At
     and no (Sl + Dot) & deducedAlias[n.t].elems)
}
check importAliasUsable for 2 but 8 seq, 5 int

// txtar Memo references. An alias is a key (txtar Key-value) or a
// deduced alias, so it may contain `/`; a slug can't (store model Slug).
sig Ref { alias: seq Ch, slug: seq Ch, written: seq Ch }
fact {
  all r: Ref {
    some r.alias and some r.slug
    Sl not in r.slug.elems
    r.written = r.alias.append[(0 -> Sl)].append[r.slug]
  }
}
assert referenceReadsBack {
  all r: Ref | #r.alias < 4 and #r.slug < 4 implies
    (let k = max[r.written.Sl] |
      r.written.subseq[0, sub[k, 1]] = r.alias
      and r.written.subseq[add[k, 1], sub[#r.written, 1]] = r.slug)
}
check referenceReadsBack for 2 but 8 seq, 5 int
