/*
 * spec/store-model.md: which stores are left out (Problems,
 * `duplicate-store`), deduced aliases (Imports 1), and memo references
 * (Memo references).
 */
// RENDER: L=a Dot=. Sl=/
// HIDE: Ch L Dot Sl
module store_model

// ---------------------------------------------------------------------
// Problems: "A store left out as a whole is not loaded: it takes part in
// neither `duplicate-store` nor imports." `duplicate-store`: "A store has
// the same name as one before it in store order", left out: "The later
// store". The rule refers to itself: whether a store is left out depends
// on which earlier stores are. The checks ask whether that has exactly
// one answer.

sig SName {}
sig LStore { rank: one Int, sname: lone SName, versionBroken: lone LStore }
fact {
  all disj s, t: LStore | s.rank != t.rank
  all s: LStore | s.versionBroken in s
}

pred leftOut[out: set LStore] {
  all s: LStore | s in out iff
    (some s.versionBroken
     or some t: LStore - out | t.rank < s.rank and some s.sname and t.sname = s.sname)
}

assert leftOutIsUnique {
  all o1, o2: set LStore | leftOut[o1] and leftOut[o2] implies o1 = o2
}
check leftOutIsUnique for 5

// Problems: of two stores with the same name, the later one is left out,
// unless the earlier one already is.
assert firstLoadedNameWins {
  all out: set LStore | leftOut[out] implies
    (all disj s, t: LStore - out | some s.sname implies s.sname != t.sname)
}
check firstLoadedNameWins for 5

// ---------------------------------------------------------------------
// Imports 1: "The deduced alias is the name's last element up to its
// first dot ... No element of a name starts with a dot, so a deduced
// alias is never empty." Names are byte classes: a letter (any byte
// Name allows but `.` and `/`), `.`, and `/`.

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
// Memo references: "Slugs can't contain `/`, so a memo reference without
// one is a bare slug. In a memo reference with a `/`, the last `/`
// separates the alias from the slug". Imports 2: an explicit alias is
// "one or more bytes other than line feed (0x0A) and carriage return
// (0x0D)", so it may contain `/`. Slug: "contains no `/`".
//
// Every import alias and slug pair is written as ALIAS/SLUG; the check
// is that the reading of ALIAS/SLUG gives back that pair.
sig Ref { alias: seq Ch, slug: seq Ch, written: seq Ch }
fact {
  all r: Ref {
    some r.alias
    Sl not in r.slug.elems
    r.written = r.alias.append[(0 -> Sl)].append[r.slug]
  }
}
assert referenceReadsBack {
  all r: Ref | #r.alias < 4 and #r.slug < 4 implies
    (let k = max[r.written.Sl] |
      r.written.subseq[0, sub[k, 1]] = r.alias
      and (k = sub[#r.written, 1] implies no r.slug else r.written.subseq[add[k, 1], sub[#r.written, 1]] = r.slug))
}
check referenceReadsBack for 2 but 8 seq, 5 int
