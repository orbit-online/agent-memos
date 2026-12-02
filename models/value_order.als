/*
 * spec/memo.md Types: the order of `number` and `version` values, and
 * their equality.
 *
 * Types: "When a constraint is checked (Covers), each value is first
 * read (Filters). The values are then compared by the equality of their
 * type, or, in an ordering constraint, by the order of their type."
 * The other models take that order as one strict total order on value
 * atoms (README, Abstractions). This model checks that the two orders
 * the spec defines part by part are total preorders, and that their
 * equality is the one the other models assume: an equivalence.
 *
 * A value here is its parts, not its bytes. A `version` value is its
 * release and pre-release, split into components, integers and texts as
 * `version` 1 to 3 split them; the build metadata is left out, since 1
 * ignores it. An integer is the number it denotes, so leading zeros are
 * already ignored. A text is a sequence of byte codes. A
 * `number` value is its sign, integer part and fraction digits.
 */
// HIDE: Run DRun TRun Comp Pre Zero
module value_order

// ---------------------------------------------------------------------
// `number`: "`number` values are equal and ordered as the decimals they
// denote, without rounding: `0.1` equals `0.10`, and `-0` equals `0`."
//
// ABNF: `number = [ "-" ] int [ frac ]`, `int = "0" / ( %x31-39 *DIGIT )`,
// `frac = "." 1*DIGIT`. The integer part is `0` or `1` and the fraction
// at most two such digits (`f0`, `f1`; `places` says how many are
// written), so a value denotes a whole number of hundredths. The scope bounds
// the checks to those values.

sig Number { neg: lone Number, whole, places, f0, f1, h: one Int }
fact numberForm {
  all n: Number {
    n.neg in n
    n.whole >= 0 and n.whole <= 1
    n.places >= 0 and n.places <= 2
    n.f0 >= 0 and n.f0 <= 1 and n.f1 >= 0 and n.f1 <= 1
    n.places < 1 implies n.f0 = 0
    n.places < 2 implies n.f1 = 0
    n.h = hundredths[n]
  }
}
// The decimal a value denotes, in hundredths.
fun hundredths[n: Number]: Int {
  let m = add[mul[n.whole, 100], add[mul[n.f0, 10], n.f1]] |
    (some n.neg) implies sub[0, m] else m
}
pred numLess[a, b: Number] { a.h < b.h }
pred numEqual[a, b: Number] { not numLess[a, b] and not numLess[b, a] }

// `number`: the order is a total preorder, and its equality is "as the
// decimals they denote". Holds by construction: the order is that of
// Int.
assert numberOrderIsTotalPreorder {
  all a, b, c: Number {
    not numLess[a, a]
    numLess[a, b] and numLess[b, c] implies numLess[a, c]
    numLess[a, b] or numLess[b, a] or numEqual[a, b]
    numEqual[a, b] iff a.h = b.h
  }
}
check numberOrderIsTotalPreorder for 3 but 8 int, 1 Comp, 1 Run, 0 Version, 0 Pre

// `number`: "`0.1` equals `0.10`, and `-0` equals `0`."
assert numberExamples {
  all a, b: Number {
    (no a.neg and a.whole = 0 and a.places = 1 and a.f0 = 1
     and no b.neg and b.whole = 0 and b.places = 2 and b.f0 = 1 and b.f1 = 0) implies numEqual[a, b]
    (some a.neg and a.whole = 0 and a.places = 0
     and no b.neg and b.whole = 0 and b.places = 0) implies numEqual[a, b]
  }
}
check numberExamples for 2 but 8 int, 1 Comp, 1 Run, 0 Version, 0 Pre

// ---------------------------------------------------------------------
// `version`
//
// 3: "Each component is split into integers and texts wherever a digit
// (`0` to `9`) meets another byte. Two components are compared from the
// start, an integer or text at a time:
// - two integers by value, leading zeros ignored;
// - two texts byte by byte, a prefix of the other first;
// - an integer before a text (`5` before `latest`).
// A component that ends before the other sorts first (`5` before `5a`)."
// An integer is a DRun here, a text a TRun.

abstract sig Run {}
sig DRun extends Run { val: one Int }
sig TRun extends Run { bytes: seq Int }
sig Comp { runs: seq Run }
fact runForm {
  all r: DRun | r.val >= 0
  all r: TRun | some r.bytes and (all i: r.bytes.inds | r.bytes[i] >= 1 and r.bytes[i] <= 3)
  // Runs are longest: no two digit runs, and no two other runs, follow
  // each other.
  all c: Comp, i: c.runs.inds | add[i, 1] in c.runs.inds implies
    (c.runs[i] in DRun iff c.runs[add[i, 1]] in TRun)
}

// Byte by byte, a prefix first.
pred bytesLess[s, t: seq Int] {
  (some i: s.inds & t.inds | s[i] < t[i] and (all j: s.inds | j < i implies s[j] = t[j]))
  or (#s < #t and (all j: s.inds | s[j] = t[j]))
}
pred runLess[a, b: Run] {
  (a in DRun and b in TRun)
  or (a + b in DRun and a.val < b.val)
  or (a + b in TRun and bytesLess[a.bytes, b.bytes])
}
pred runEqual[a, b: Run] {
  (a + b in DRun and a.val = b.val) or (a + b in TRun and a.bytes = b.bytes)
}
pred compLess[c, d: Comp] {
  (some i: c.runs.inds & d.runs.inds | runLess[c.runs[i], d.runs[i]]
     and (all j: c.runs.inds | j < i implies runEqual[c.runs[j], d.runs[j]]))
  or (#c.runs < #d.runs and (all j: c.runs.inds | runEqual[c.runs[j], d.runs[j]]))
}
// 3 and "equal when neither sorts before the other": as many integers
// and texts, each equal to the one at the same place.
pred compEqual[c, d: Comp] {
  #c.runs = #d.runs and (all j: c.runs.inds | runEqual[c.runs[j], d.runs[j]])
}

// 4: "Two releases are compared component by component. The shorter
// release is compared as if it ended in `0` components, and an empty
// component counts as `0`, so `5.5`, `5.5.0` and `5.5.` are equal."
one sig Zero in Comp {}
fact zero { #Zero.runs = 1 and Zero.runs[0] in DRun and Zero.runs[0].val = 0 }
fun compAt[r: seq Comp, i: Int]: Comp { (i in r.inds and some r[i].runs) implies r[i] else Zero }
fun width[r, s: seq Comp]: set Int { r.inds + s.inds }
pred relLess[r, s: seq Comp] {
  some i: width[r, s] | compLess[compAt[r, i], compAt[s, i]]
    and (all j: width[r, s] | j < i implies compEqual[compAt[r, j], compAt[s, j]])
}
pred relEqual[r, s: seq Comp] {
  all i: width[r, s] | compEqual[compAt[r, i], compAt[s, i]]
}

// 5: "When two values have equal releases, one with a pre-release sorts
// first. Two pre-releases are compared component by component as in 3.
// When the longer pre-release starts with the components of the shorter
// one, the shorter one sorts first (`rc` before `rc.1`)."
pred preLess[p, q: seq Comp] {
  (some i: p.inds & q.inds | compLess[p[i], q[i]]
     and (all j: p.inds | j < i implies compEqual[p[j], q[j]]))
  or (#p < #q and (all j: p.inds | compEqual[p[j], q[j]]))
}
pred preEqual[p, q: seq Comp] {
  #p = #q and (all j: p.inds | compEqual[p[j], q[j]])
}

// 1 and 2: "Before it, the first `-` ends the release and starts the
// pre-release. A value without a `-` there has no pre-release." "The
// release and the pre-release are each split at every `.` into
// components." Splitting gives at least one component, an empty one
// for an empty release or pre-release (`-1`, `5-`).
sig Pre { comps: seq Comp }
sig Version { rel: seq Comp, pre: lone Pre }
fact versionForm {
  all v: Version | some v.rel
  all p: Pre | some p.comps
}

pred verLess[a, b: Version] {
  relLess[a.rel, b.rel]
  or (relEqual[a.rel, b.rel] and some a.pre and no b.pre)
  or (relEqual[a.rel, b.rel] and some a.pre and some b.pre and preLess[a.pre.comps, b.pre.comps])
}
// "Two `version` values are equal when neither sorts before the other."
pred verEqual[a, b: Version] { not verLess[a, b] and not verLess[b, a] }

// The order is a strict weak order: irreflexive and transitive, with
// "neither sorts before the other" transitive too. Its reflexive
// closure is then a total preorder, and equality an equivalence, which
// is what Covers and the other models assume. The scope bounds it to
// three values of up to two components each, three components in all,
// `0` included, with up to two runs each.
assert versionOrderIsTotalPreorder {
  all a, b, c: Version {
    not verLess[a, a]
    verLess[a, b] and verLess[b, c] implies verLess[a, c]
    verEqual[a, b] and verEqual[b, c] implies verEqual[a, c]
  }
}
check versionOrderIsTotalPreorder for 3 but 0 Number, 3 Comp, 3 Run, 2 seq, 3 int

// "Two `version` values are equal when neither sorts before the other"
// against the equality the parts state: integers and texts equal (3),
// "`5.5`, `5.5.0` and `5.5.` are equal" (4), equal releases (5) and pre-releases compared "as
// in 3".
assert versionEqualityIsPartwise {
  all a, b: Version | verEqual[a, b] iff
    (relEqual[a.rel, b.rel] and (no a.pre iff no b.pre)
     and (some a.pre implies preEqual[a.pre.comps, b.pre.comps]))
}
check versionEqualityIsPartwise for 3 but 0 Number, 3 Comp, 3 Run, 2 seq, 3 int

// The examples. Byte codes stand for letters, so `latest`, `a` and
// `rc` are any non-digit runs, and `5` any digit run.

// 3: "an integer before a text (`5` before `latest`)".
assert digitRunFirst {
  all c, d: Comp |
    (#c.runs = 1 and c.runs[0] in DRun and #d.runs = 1 and d.runs[0] in TRun) implies compLess[c, d]
}
check digitRunFirst for 3 but 0 Number, 0 Version, 0 Pre, 2 seq, 3 int

// 3: "A component that ends before the other sorts first (`5` before
// `5a`)."
assert fewerRunsFirst {
  all c, d: Comp |
    (#c.runs = 1 and c.runs[0] in DRun and #d.runs = 2 and runEqual[c.runs[0], d.runs[0]])
      implies compLess[c, d]
}
check fewerRunsFirst for 3 but 0 Number, 0 Version, 0 Pre, 2 seq, 3 int

// 4: "The shorter release is compared as if it ended in `0` components",
// "so `5.5` [and] `5.5.0` [...] are equal."
assert missingIsZero {
  all a, b: Version |
    (no a.pre and no b.pre and #a.rel = 2 and #b.rel = 3
     and compEqual[a.rel[0], b.rel[0]] and compEqual[a.rel[1], b.rel[1]] and compEqual[b.rel[2], Zero])
      implies verEqual[a, b]
}
check missingIsZero for 2 but 0 Number, 0 Pre, 4 Comp, 4 Run, 3 seq, 3 int

// 5: "When the longer pre-release starts with the components of the
// shorter one, the shorter one sorts first (`rc` before `rc.1`)."
assert missingPreFirst {
  all a, b: Version |
    (relEqual[a.rel, b.rel] and some a.pre and some b.pre
     and #a.pre.comps = 1 and #b.pre.comps = 2 and compEqual[a.pre.comps[0], b.pre.comps[0]])
      implies verLess[a, b]
}
check missingPreFirst for 2 but 0 Number, 4 Comp, 4 Run, 2 seq, 3 int

// 4: "an empty component counts as `0`, so `5.5` [and] `5.5.` [...] are
// equal."
assert emptyIsZero {
  all a, b: Version |
    (no a.pre and no b.pre and #a.rel = 2 and no a.rel[1].runs
     and #b.rel = 1 and compEqual[a.rel[0], b.rel[0]]) implies verEqual[a, b]
}
check emptyIsZero for 3 but 0 Number, 3 Comp, 3 Run, 2 seq, 3 int
