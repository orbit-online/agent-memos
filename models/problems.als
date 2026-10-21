/*
 * spec/store-model.md Problems: what a broken store leaves out, against
 * its promise, "Leaving a part out only ever removes instructions from
 * what the implementation prints: it never adds one or changes what one
 * says."
 *
 * The promise is read against the store taken at face value: every
 * property used as written, a property given twice with the same value
 * used once. What is printed with the parts left out has to be a subset
 * of what is printed at face value.
 *
 * Three stores, in store order (`so`). Each memo has instructions (so
 * is in an answer unless absent) and a `state`.
 */
// HIDE: State Enabled Disabled
module problems
open util/ordering[St] as so

abstract sig State {}
one sig Enabled, Disabled extends State {}

sig SName {}
sig St {
  name: lone SName,
  nameTwice: lone St      // the `name` property given twice, same value
}
sig M {
  store: one St,
  state: lone State,
  stateTwice: lone M      // the `state` pragma given twice, same value
}
fact {
  all s: St | s.nameTwice in s and (some s.nameTwice implies some s.name)
  all m: M | m.stateTwice in m and (some m.stateTwice implies some m.state)
}

// Pragmas: "A memo without a `state` pragma is enabled." Absent memos:
// a disabled memo is absent from answers.
pred enabledAs[m: M, st: lone State] { st != Disabled }

// duplicate-store: "A store has the same name as one before it in store
// order", left out: "The later store". "A store left out as a whole ...
// takes part in neither `duplicate-store` nor imports", so the rule
// refers to itself; store_model.als checks it has one answer. `nm` is
// the name each store is loaded with, `out` the stores left out.
pred duplicates[out: set St, nm: St -> lone SName] {
  all s: St | s in out iff some t: so/prevs[s] - out | some s.nm and t.nm = s.nm
}
// The stores each reading leaves out: at face value, and with the parts
// left out.
abstract sig Reading { out: set St }
one sig Face, Kept extends Reading {}
fact {
  duplicates[Face.out, faceName]
  duplicates[Kept.out, keptName]
}

// At face value.
fun faceName: St -> lone SName { name }
fun facePrinted: set M { { m: M | m.store not in Face.out and enabledAs[m, m.state] } }

// With the parts left out. Problems: "A broken property is one with ...
// a property that doesn't repeat and is given twice. When a property
// that doesn't repeat is given twice, every occurrence is left out."
// `store` row: "A broken name or description", left out: "The property.
// A store whose name is left out is unnamed."
fun keptName: St -> lone SName { { s: St, n: SName | s.name = n and no s.nameTwice } }

// `pragmas` row: "A broken pragma", left out: "The memo." Reading A:
// the row decides, so a memo with `state` twice is left out.
fun printedA: set M {
  { m: M | m.store not in Kept.out and no m.stateTwice and enabledAs[m, m.state] }
}
// Reading B: the paragraph decides, so every `state` is left out and the
// memo stays, without a `state` pragma.
fun printedB: set M {
  { m: M | m.store not in Kept.out and
      (some m.stateTwice implies enabledAs[m, none] else enabledAs[m, m.state]) }
}

// ---------------------------------------------------------------------

// The two readings of a twice-given `state` print the same.
// KNOWN: they don't (the rule for properties given
// twice against the `pragmas` row). Reading A
// leaves out the memo; reading B drops `state=disabled` and prints a
// memo its author disabled.
assert stateTwiceReadingsAgree {
  printedA = printedB
}
check stateTwiceReadingsAgree for 3 but exactly 3 St expect 1

// The promise, reading B, with no store name given twice.
// KNOWN: `state=disabled` given twice is left out as a property, the memo
// is enabled, and its instructions are added.
assert promiseStateB {
  no nameTwice implies printedB in facePrinted
}
check promiseStateB for 3 but exactly 3 St expect 1

// The promise, reading A, with no store name given twice: holds.
assert promiseStateA {
  no nameTwice implies printedA in facePrinted
}
check promiseStateA for 3 but exactly 3 St

// The promise for a store name given twice.
// KNOWN: two stores named `n`, one of them giving `name=n` twice. At
// face value the second is a `duplicate-store` and left out. With the
// twice-given name left out, that store is unnamed, there is no
// duplicate, and the second store's memos are added.
assert promiseName {
  printedA in facePrinted
}
check promiseName for 3 but exactly 3 St expect 1
