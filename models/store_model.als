/*
 * spec/memo.md: which stores are omitted (Store problems,
 * `duplicate-store`). spec/encodings/txtar.md: deduced aliases
 * (`store/imports` 1 to 3), and memo references (Memo references).
 */
// RENDER: L=a At=@ Dot=. Sl=/
// HIDE: Ch L At Dot Sl
module store_model

// ---------------------------------------------------------------------
// Store problems: "A store omitted as a whole participates in neither
// `duplicate-store` nor imports." `duplicate-store`: "A store has the
// same name as one before it in store order", omitted: "The later
// store". The rule refers to itself: whether a store is omitted
// depends on which earlier stores are. The checks ask whether that has
// exactly one answer. A store without a name is omitted as a whole
// (`store`), and so is one with a `version` problem.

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

// ---------------------------------------------------------------------
// txtar `store/imports`. store model Name: "A name is one or more bytes
// other than line feed (0x0A) and carriage return (0x0D)." Names are
// byte classes: a letter (any byte Name allows but `.`, `/` and `@`),
// `@`, `.`, and `/`.
//
// 1: "A store name splits at each `/` into elements. The deduced alias
// is the last element of the store name, up to the first dot in the
// element, or the whole element if it has no dot". 2: "An `import` line
// whose deduced alias would be empty or would start with `@` (0x40) is
// broken. A broken import has no alias." 3: "The rule on shared aliases
// (4) and the `import` problem ... don't apply to an import whose alias
// starts with `@`."

abstract sig Ch {}
one sig L, At, Dot, Sl extends Ch {}
sig SNameText { t: seq Ch }
fact { all n: SNameText | some n.t }

// The deduced alias: from after the last `/` up to the first dot after
// it, or to the end.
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

// Name no longer keeps a deduced alias from being empty: `.memo` and
// `a/` are names. Before 2, an `import` line of such a name had no
// alias.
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

// ---------------------------------------------------------------------
// txtar Memo references: "A qualified memo reference is written
// `ALIAS/SLUG`, where the last `/` ends the alias". An alias is a key
// (txtar Key-value: "one or more bytes other than carriage return") or
// a deduced alias, so it may contain `/`. store model Slug: "A slug is
// one or more bytes other than `/` (0x2F), line feed (0x0A) and
// carriage return (0x0D)".
//
// Every import alias and slug pair is written as ALIAS/SLUG; the check
// is that the reading of ALIAS/SLUG gives back that pair.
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
