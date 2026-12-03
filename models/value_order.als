/*
 * spec/memo.md Types: the order of `number` and `version` values, and
 * their equality.
 *
 * The other models take the order of a type as one strict total order
 * on value atoms. This model checks that the two orders the spec defines
 * part by part are total preorders, and that their equality is an
 * equivalence, as the other models assume.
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

// `number`. The integer part is `0` or `1` and the fraction at most two
// such digits (`f0`, `f1`; `places` of them written), so a value denotes
// a whole number of hundredths. The scope bounds the checks to those
// values.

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

// Types, `number`: a total preorder whose equality is that of the
// decimals. Holds by construction.
assert numberOrderIsTotalPreorder {
  all a, b, c: Number {
    not numLess[a, a]
    numLess[a, b] and numLess[b, c] implies numLess[a, c]
    numLess[a, b] or numLess[b, a] or numEqual[a, b]
    numEqual[a, b] iff a.h = b.h
  }
}
check numberOrderIsTotalPreorder for 3 but 8 int, 1 Comp, 1 Run, 0 Version, 0 Pre

// Types, `number`: the examples
assert numberExamples {
  all a, b: Number {
    (no a.neg and a.whole = 0 and a.places = 1 and a.f0 = 1
     and no b.neg and b.whole = 0 and b.places = 2 and b.f0 = 1 and b.f1 = 0) implies numEqual[a, b]
    (some a.neg and a.whole = 0 and a.places = 0
     and no b.neg and b.whole = 0 and b.places = 0) implies numEqual[a, b]
  }
}
check numberExamples for 2 but 8 int, 1 Comp, 1 Run, 0 Version, 0 Pre

// `version` 3. An integer is a DRun, a text a TRun.

abstract sig Run {}
sig DRun extends Run { val: one Int }
sig TRun extends Run { bytes: seq Int }
sig Comp { runs: seq Run }
fact runForm {
  all r: DRun | r.val >= 0
  all r: TRun | some r.bytes and (all i: r.bytes.inds | r.bytes[i] >= 1 and r.bytes[i] <= 3)
  // Runs are longest: digit runs and other runs alternate.
  all c: Comp, i: c.runs.inds | add[i, 1] in c.runs.inds implies
    (c.runs[i] in DRun iff c.runs[add[i, 1]] in TRun)
}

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
// Neither sorts before the other (3).
pred compEqual[c, d: Comp] {
  #c.runs = #d.runs and (all j: c.runs.inds | runEqual[c.runs[j], d.runs[j]])
}

// `version` 4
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

// `version` 5
pred preLess[p, q: seq Comp] {
  (some i: p.inds & q.inds | compLess[p[i], q[i]]
     and (all j: p.inds | j < i implies compEqual[p[j], q[j]]))
  or (#p < #q and (all j: p.inds | compEqual[p[j], q[j]]))
}
pred preEqual[p, q: seq Comp] {
  #p = #q and (all j: p.inds | compEqual[p[j], q[j]])
}

// `version` 1 and 2. Splitting gives at least one component, an empty
// one for an empty release or pre-release (`-1`, `5-`).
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
pred verEqual[a, b: Version] { not verLess[a, b] and not verLess[b, a] }

// Types, `version`: a strict weak order, so equality is an equivalence,
// as Covers and the other models assume. Bounded to three values, three
// components in all, `0` included, up to two runs each.
assert versionOrderIsTotalPreorder {
  all a, b, c: Version {
    not verLess[a, a]
    verLess[a, b] and verLess[b, c] implies verLess[a, c]
    verEqual[a, b] and verEqual[b, c] implies verEqual[a, c]
  }
}
check versionOrderIsTotalPreorder for 3 but 0 Number, 3 Comp, 3 Run, 2 seq, 3 int

// Types, `version`: equality against the parts (3 to 5)
assert versionEqualityIsPartwise {
  all a, b: Version | verEqual[a, b] iff
    (relEqual[a.rel, b.rel] and (no a.pre iff no b.pre)
     and (some a.pre implies preEqual[a.pre.comps, b.pre.comps]))
}
check versionEqualityIsPartwise for 3 but 0 Number, 3 Comp, 3 Run, 2 seq, 3 int

// The examples. Byte codes stand for letters, so `latest`, `a` and
// `rc` are any non-digit runs, and `5` any digit run.

// Types, `version` 3: `5` before `latest`
assert digitRunFirst {
  all c, d: Comp |
    (#c.runs = 1 and c.runs[0] in DRun and #d.runs = 1 and d.runs[0] in TRun) implies compLess[c, d]
}
check digitRunFirst for 3 but 0 Number, 0 Version, 0 Pre, 2 seq, 3 int

// Types, `version` 3: `5` before `5a`
assert fewerRunsFirst {
  all c, d: Comp |
    (#c.runs = 1 and c.runs[0] in DRun and #d.runs = 2 and runEqual[c.runs[0], d.runs[0]])
      implies compLess[c, d]
}
check fewerRunsFirst for 3 but 0 Number, 0 Version, 0 Pre, 2 seq, 3 int

// Types, `version` 4: `5.5` equals `5.5.0`
assert missingIsZero {
  all a, b: Version |
    (no a.pre and no b.pre and #a.rel = 2 and #b.rel = 3
     and compEqual[a.rel[0], b.rel[0]] and compEqual[a.rel[1], b.rel[1]] and compEqual[b.rel[2], Zero])
      implies verEqual[a, b]
}
check missingIsZero for 2 but 0 Number, 0 Pre, 4 Comp, 4 Run, 3 seq, 3 int

// Types, `version` 5: `rc` before `rc.1`
assert missingPreFirst {
  all a, b: Version |
    (relEqual[a.rel, b.rel] and some a.pre and some b.pre
     and #a.pre.comps = 1 and #b.pre.comps = 2 and compEqual[a.pre.comps[0], b.pre.comps[0]])
      implies verLess[a, b]
}
check missingPreFirst for 2 but 0 Number, 4 Comp, 4 Run, 2 seq, 3 int

// Types, `version` 4: `5.5` equals `5.5.`
assert emptyIsZero {
  all a, b: Version |
    (no a.pre and no b.pre and #a.rel = 2 and no a.rel[1].runs
     and #b.rel = 1 and compEqual[a.rel[0], b.rel[0]]) implies verEqual[a, b]
}
check emptyIsZero for 3 but 0 Number, 3 Comp, 3 Run, 2 seq, 3 int
