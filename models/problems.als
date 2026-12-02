/*
 * spec/memo.md Store problems: what a broken store omits, against its
 * promise, "Omitting a memo, a filter, an attribute or a type only ever
 * removes instructions from what the implementation prints: it never
 * adds one or changes the text of one."
 *
 * For a key that doesn't repeat, txtar Key-value 4: "the implementation
 * uses the last line ... Earlier lines are not checked." Stating it more
 * than once is the txtar problem `duplicate-property`, for which
 * "Nothing" is omitted. The promise is read
 * against the store with every earlier occurrence deleted: what is
 * printed for the store as given has to be a subset of what is printed
 * for that one.
 *
 * Three stores, in store order (`so`). Each memo has instructions (so
 * is in an answer unless absent) and a `state`. An earlier occurrence of
 * `name` or `state` may hold any value, the last one's included.
 *
 * Store properties: `name` is required. The `store` problem omits a
 * store with a missing name "as a whole". Every value here is valid, so
 * a name is only ever missing, never broken.
 */
// HIDE: State Enabled Disabled
module problems
open util/ordering[St] as so

abstract sig State {}
one sig Enabled, Disabled extends State {}

sig SName {}
sig St {
  name: lone SName,         // the last occurrence of `name`
  nameEarlier: lone SName   // an earlier occurrence, if `name` is given twice
}
sig M {
  store: one St,
  state: lone State,        // the last occurrence of `state`
  stateEarlier: lone State  // an earlier occurrence, if `state` is given twice
}
fact {
  all s: St | some s.nameEarlier implies some s.name
  all m: M | some m.stateEarlier implies some m.state
}

// Pragmas: "A memo without a `state` pragma is enabled." Absent memos:
// a disabled memo is absent from answers.
pred enabledAs[st: lone State] { st != Disabled }

// `store`: "A missing or broken name", omitted: "For a missing or
// broken name, the store as a whole." duplicate-store: "A store has the
// same name as one before it in store order", omitted: "The later
// store". "A store omitted as a whole participates in neither
// `duplicate-store` nor imports", so the rule refers to itself;
// store_model.als checks it has one answer. `nm` is the name of each
// store, `out` the stores omitted.
pred duplicates[out: set St, nm: St -> lone SName] {
  all s: St | s in out iff
    (no s.nm or some t: so/prevs[s] - out | some s.nm and t.nm = s.nm)
}
// The stores each reading omits: with every earlier occurrence
// deleted, and as given.
abstract sig Reading { out: set St }
one sig Last, Given extends Reading {}
fact {
  duplicates[Last.out, name]
  duplicates[Given.out, givenName]
}

// With every earlier occurrence deleted.
fun lastPrinted: set M { { m: M | m.store not in Last.out and enabledAs[m.state] } }

// As given. `duplicate-property` omits nothing, and the property
// takes its last occurrence, so the earlier ones never count. `pragmas`
// row: every value here is valid, so it doesn't apply. `store` row:
// only for a missing name, in `duplicates`.
fun givenName: St -> lone SName { name }
fun givenPrinted: set M { { m: M | m.store not in Given.out and enabledAs[m.state] } }

// ---------------------------------------------------------------------

// The promise, for `state` and `name` given twice with any values.
assert promise {
  givenPrinted in lastPrinted
}
check promise for 3 but exactly 3 St

// A store gives `state` twice with different values, and the memo is
// printed: the case of an earlier `state` with a value other than the
// last one is reachable.
run stateTwiceDiffers {
  some m: givenPrinted | some m.stateEarlier and m.stateEarlier != m.state
} for 3 but exactly 3 St
