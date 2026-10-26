/*
 * spec/memo.md: Matching (Covers and Overlaps).
 *
 * Abstractions (see README.md):
 * - A value is an atom. Two values are equal by their type exactly when
 *   they are the same atom, so Types' equalities are already applied.
 * - Ordered types share one strict total order `lt` over all values.
 *   Which attribute names have an ordered type is `OrderedName`.
 * - A glob is an atom that matches an arbitrary set of values. Globs
 *   are left out of ordered types and ordering constraints (Types).
 * - A notification is a relation from attribute names to values: a set
 *   of attributes, several per attribute name allowed (Query
 *   terminology, Attribute name; Notifications 2).
 * - A single-valued notification picks one value per attribute name.
 *   Every constraint names one attribute name, so a filter covers a
 *   notification exactly when, for each attribute name it constrains,
 *   some value of that attribute name satisfies all its constraints on
 *   it (Covers 2 to 4). `covers` is written that way, `overlaps`
 *   likewise; `coversIsMatching` and `overlapsIsOverlaps` check both
 *   against the definitions as written.
 * - "a value a notification can have" (Overlaps 1) is any value atom.
 */
// HIDE: Op Shape
module query_language

sig Name {}
sig OrderedName in Name {}

abstract sig Pattern { matches: set Value }
sig Value extends Pattern { lt: set Value }
sig Glob extends Pattern {}

fact values {
  all v: Value | v.matches = v
  // lt is a strict total order
  no iden & lt
  all a, b, c: Value | a->b in lt and b->c in lt implies a->c in lt
  all disj a, b: Value | a->b in lt or b->a in lt
}

abstract sig Op {}
one sig Eq, Ne, Lt, Le, Gt, Ge extends Op {}
fun ordering: set Op { Lt + Le + Gt + Ge }

abstract sig Shape {}
one sig Single, SetOf extends Shape {}

sig Constraint {
  name: one Name,
  op: one Op,
  shape: one Shape,
  vals: set Pattern
}

fact wellFormed {
  all c: Constraint {
    c.shape = Single implies one c.vals
    // Covers 4, Types: ordering constraints need an ordered type, no set
    c.op in ordering implies (c.name in OrderedName and c.shape = Single and c.vals in Value)
    // Types: ordered types take no globs
    c.name in OrderedName implies c.vals in Value
  }
}

sig Filter { cs: set Constraint }
sig Memo { fs: set Filter }
sig Notif { a: Name -> Value }

fun names[n: Notif]: set Name { n.a.Value }
fun on[f: Filter, nm: Name]: set Constraint { f.cs & name.nm }

// Covers 4
pred sat[c: Constraint, x: Value] {
  c.op = Eq implies x in c.vals.matches
  c.op = Ne implies x not in c.vals.matches
  c.op = Lt implies x->c.vals in lt
  c.op = Le implies (x = c.vals or x->c.vals in lt)
  c.op = Gt implies c.vals->x in lt
  c.op = Ge implies (x = c.vals or c.vals->x in lt)
}

pred satAll[cs: set Constraint, x: Value] { all c: cs | sat[c, x] }

// Covers 2 to 4
pred covers[f: Filter, n: Notif] {
  all nm: f.cs.name | some x: n.a[nm] | satAll[f.on[nm], x]
}
pred memoCovers[m: Memo, n: Notif] { some f: m.fs | covers[f, n] }

// Overlaps 1 and 2: a completion adds a value for every attribute name
// the notification lacks, and never adds to one it has.
pred overlaps[f: Filter, n: Notif] {
  all nm: f.cs.name |
    nm in names[n] implies (some x: n.a[nm] | satAll[f.on[nm], x])
    else (some x: Value | satAll[f.on[nm], x])
}

// A shortcut for Overlaps that the spec doesn't state: drop
// every constraint on an attribute name the notification lacks, check
// the rest covers it.
pred shortcut[f: Filter, n: Notif] {
  all nm: f.cs.name & names[n] | some x: n.a[nm] | satAll[f.on[nm], x]
}

// A filter that can be satisfied: some notification satisfies it.
pred satisfiable[f: Filter] {
  all nm: f.cs.name | some x: Value | satAll[f.on[nm], x]
}

pred singleValued[s: Notif] { all nm: Name | lone s.a[nm] }
pred svOf[s, n: Notif] { singleValued[s] and s.a in n.a and names[s] = names[n] }

// Covers 2 to 4 as written: a filter covers a notification when it
// covers one of its single-valued notifications, which satisfies a
// constraint when it has an attribute with the constraint's attribute
// name and that attribute's value satisfies it.
pred coversSV[f: Filter, s: Notif] {
  all c: f.cs | some s.a[c.name] and sat[c, s.a[c.name]]
}
pred coversLit[f: Filter, n: Notif] { some s: Notif | svOf[s, n] and coversSV[f, s] }
pred memoCoversLit[m: Memo, n: Notif] { some f: m.fs | coversLit[f, n] }

// Overlaps 1 and 2 as written: a completion of a single-valued
// notification is single-valued and keeps every attribute it has.
pred completes[c, s: Notif] { singleValued[c] and s.a in c.a }
pred overlapsLit[f: Filter, n: Notif] {
  some s, c: Notif | svOf[s, n] and completes[c, s] and coversSV[f, c]
}

// The literal definitions quantify over notifications, and a check only
// sees the atoms an instance has. This closes the instance under
// single-valued notifications: there is an empty one, and setting any
// attribute name of one to any value gives another. Every single-valued
// notification over the instance's names and values is then an atom.
pred allSV {
  some n: Notif | no n.a
  all s: Notif, nm: Name, x: Value | singleValued[s] implies
    some s2: Notif | s2.a = s.a ++ nm -> x
}

// ---------------------------------------------------------------------

// The header's abstraction: `covers` and `overlaps`, written per
// attribute name, say what Matching and Overlaps say over single-valued
// notifications and completions. Every check below that uses them rests
// on these two. Two names and two values already need 9
// single-valued notifications.
assert coversIsMatching {
  allSV implies all f: Filter, n: Notif | covers[f, n] iff coversLit[f, n]
}
check coversIsMatching for 3 but 2 Name, 2 Value, 1 Glob, 11 Notif
assert overlapsIsOverlaps {
  allSV implies all f: Filter, n: Notif | overlaps[f, n] iff overlapsLit[f, n]
}
check overlapsIsOverlaps for 3 but 2 Name, 2 Value, 1 Glob, 11 Notif
// The closure leaves instances to check: some has two names, two
// values and a filter that covers a notification with two values for
// one attribute name.
pred closedInstance {
  allSV and #Name = 2 and #Value = 2
  some f: Filter, n: Notif | coversLit[f, n] and some nm: Name | #n.a[nm] > 1
}
run closedInstance for 3 but 2 Name, 2 Value, 1 Glob, 11 Notif expect 1

// Query requirements 7 (Monotonicity): "Adding an attribute to a
// notification never removes a memo that would otherwise be covered."
assert monotonicity {
  allSV implies all m: Memo, n1, n2: Notif | n1.a in n2.a and memoCoversLit[m, n1] implies memoCoversLit[m, n2]
}
check monotonicity for 3 but 2 Name, 2 Value, 1 Glob, 11 Notif

// Store model Merging stores 4, which replaced the caveat in
// Query requirements 7: "the explicit attributes with that attribute
// name replace the injected attributes of the last claimant". That
// removes an attribute as well as adding one, so monotonicity doesn't
// cover it. An instance: replacing an injected attribute stops a filter
// from covering.
pred replacementBreaksMonotonicity {
  some f: Filter, n1, n2: Notif, nm: Name |
    n2.a = n1.a - (nm -> Value) + (nm -> (n2.a[nm])) and some n2.a[nm]
    and covers[f, n1] and not covers[f, n2]
}
run replacementBreaksMonotonicity for 4 expect 1

// Query requirements 7: "Overlaps is not monotone, by design: a
// notification with more attributes has fewer completions."
pred overlapsNotMonotone {
  some f: Filter, n1, n2: Notif | n1.a in n2.a and overlaps[f, n1] and not overlaps[f, n2]
}
run overlapsNotMonotone for 4 expect 1

// Query requirements 5 (Gating on demand): "A filter that constrains a
// facet can only cover notifications containing that facet."
assert gating {
  allSV implies all f: Filter, n: Notif | coversLit[f, n] implies f.cs.name in names[n]
}
check gating for 3 but 2 Name, 2 Value, 1 Glob, 11 Notif

// Query requirements 8 (Union): "The memos that cover a notification
// are the union of the memos that cover each of its single-valued
// notifications".
assert union {
  allSV implies all m: Memo, n: Notif |
    memoCoversLit[m, n] iff some s: Notif | svOf[s, n] and memoCoversLit[m, s]
}
check union for 3 but 2 Name, 2 Value, 1 Glob, 11 Notif

// Every filter that covers a notification overlaps it: Overlaps 1 and 2
// with zero attributes added.
assert coversImpliesOverlaps {
  all f: Filter, n: Notif | covers[f, n] implies overlaps[f, n]
}
check coversImpliesOverlaps for 4

// When the notification has an attribute with every attribute name a
// filter constrains, the filter covers the notification exactly when it
// overlaps it: Overlaps 1 adds no attribute with a name the
// notification has.
assert overlapsIsCoversWhenComplete {
  all f: Filter, n: Notif | f.cs.name in names[n] implies (covers[f, n] iff overlaps[f, n])
}
check overlapsIsCoversWhenComplete for 4

// For every filter that can be satisfied, the shortcut and Overlaps
// agree.
assert shortcutAgreesWhenSatisfiable {
  all f: Filter, n: Notif | satisfiable[f] implies (shortcut[f, n] iff overlaps[f, n])
}
check shortcutAgreesWhenSatisfiable for 4

// The shortcut is wrong for filters whose constraints on a missing
// attribute name can't be satisfied together: it accepts them, where
// Overlaps rejects them.
pred shortcutWrong {
  some f: Filter, n: Notif | shortcut[f, n] and not overlaps[f, n]
}
run shortcutWrong for 4 expect 1

// Filters: "A set may be empty: an `=` constraint with the empty set
// (`NAME={}`) can't be satisfied." So by Overlaps 2 the filter
// overlaps nothing.
assert emptySetNeverOverlaps {
  all f: Filter, n: Notif |
    (some c: f.cs | c.op = Eq and c.shape = SetOf and no c.vals) implies not overlaps[f, n]
}
check emptySetNeverOverlaps for 4

// Two `=` constraints on one attribute name, neither a set constraint,
// can be satisfied together only when their values are equal by their
// type or one of them is a glob: Covers 4, `NAME=VALUE`, and Types,
// "compared by the equality of their type".
assert twoEquals {
  all c1, c2: Constraint, x: Value |
    (c1.name = c2.name and c1.op = Eq and c2.op = Eq and c1.shape = Single and c2.shape = Single
     and sat[c1, x] and sat[c2, x])
    implies (c1.vals = c2.vals or some (c1.vals + c2.vals) & Glob)
}
check twoEquals for 4

// Lookups 4: "The listed filters are the filters that overlap the
// notification whose attributes are the injected attributes of the
// call." With the filters `arch=amd64 topic=x` and `topic=y` and
// the injected attribute `arch=arm64`, `` `memo:list:topic` `` lists
// `y` and not `x`.
assert listedFiltersExample {
  all f1, f2: Filter, inj: Notif, arch, topic: Name, amd64, arm64, x, y: Value |
    (arch != topic and amd64 != arm64
     and f1.cs.name = arch + topic and f2.cs.name = topic
     and (all c: f1.cs + f2.cs | c.op = Eq and c.shape = Single)
     and f1.on[arch].vals = amd64 and f1.on[topic].vals = x and f2.on[topic].vals = y
     and inj.a = arch -> arm64)
    implies (not overlaps[f1, inj] and overlaps[f2, inj])
}
check listedFiltersExample for 4

// Notifications 3: "The implementation omits a malformed attribute."
// Store model Merging stores 4: "A malformed explicit attribute whose
// written attribute starts with an attribute name (Notifications 1) and
// then `=` replaces them too." By monotonicity (Query requirements 7), the memos that cover the notification are then a
// subset of those that cover the correct one. Explicit E, injected I;
// the malformed attribute is (nm, bad).
fun effective[e, i: Name -> Value]: Name -> Value { e + (i - (e.Value -> Value)) }
assert malformedGivesSubset {
  all m: Memo, actual, correct: Notif, e, i: Name -> Value, nm: Name, bad: Value |
    (nm -> bad in e
     and correct.a = effective[e, i]
     and actual.a = (e - nm -> bad) + (i - ((e.Value) -> Value)))
    implies (memoCovers[m, actual] implies memoCovers[m, correct])
}
check malformedGivesSubset for 4
