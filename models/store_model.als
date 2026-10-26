/*
 * spec/memo.md: which stores are omitted (Store problems,
 * `duplicate-store`). spec/encodings/txtar.md: deduced aliases
 * (`store/imports` 1), and memo references (Memo references).
 */
// RENDER: L=a Dot=. Sl=/
// HIDE: Ch L Dot Sl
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
// txtar `store/imports` 1: "The deduced alias is the last element of
// the store name, up to the first dot in the element". The name rules
// below and the sentence "No element of a name starts with a dot, so a
// deduced alias is never empty" are gone: store model Name allows "one
// or more bytes other than line feed (0x0A) and carriage return
// (0x0D)", and txtar `store/imports` 2 replaces the guarantee: "An
// `import` line whose deduced alias would be empty or would start with
// `@` (0x40) is broken." The check keeps the old rules. Names are byte
// classes: a letter (any byte Name allows but `.` and `/`), `.`, and
// `/`.

abstract sig Ch {}
one sig L, Dot, Sl extends Ch {}
sig SNameText { t: seq Ch }

// Name: `first *( "/" element )`; each element is one or more bytes;
// rule 1, the first element contains a dot; rule 2, no element starts
// or ends with `.`; rule 3, the name ends in `.memo` (here: `.` then a
// letter).
pred elementBounds[s: seq Ch, i, j: Int] {
  // s[i..j] is an element: maximal, slash-free, non-empty
  i <= j and (all k: s.inds | k >= i and k <= j implies s[k] != Sl)
  (i = 0 or s[sub[i, 1]] = Sl) and (j = sub[#s, 1] or s[add[j, 1]] = Sl)
}
pred validName[s: seq Ch] {
  some s and s[0] != Sl and s.last != Sl
  all k: s.inds | s[k] = Sl implies (add[k, 1] in s.inds and s[add[k, 1]] != Sl)
  all i, j: s.inds | elementBounds[s, i, j] implies (s[i] != Dot and s[j] != Dot)
  // rule 1: the first element contains a dot
  some k: s.inds | s[k] = Dot and (all m: s.inds | m < k implies s[m] != Sl)
  // rule 3
  #s >= 2 and s[sub[#s, 2]] = Dot and s.last = L
}
// The deduced alias: from after the last `/` up to the first dot after it.
fun aliasStart[s: seq Ch]: Int {
  (some s.Sl) implies add[max[s.Sl], 1] else 0
}
fun aliasLength[s: seq Ch]: Int {
  let a = aliasStart[s] |
    sub[min[{ k: s.inds | k >= a and s[k] = Dot }], a]
}

assert deducedAliasNeverEmpty {
  all n: SNameText | validName[n.t] implies aliasLength[n.t] > 0
}
check deducedAliasNeverEmpty for 2 but 8 seq, 5 int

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
