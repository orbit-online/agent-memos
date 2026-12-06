/*
 * spec/memo.md Store problems: what a broken store omits, against the
 * promise that omitting only ever removes instructions.
 *
 * For a key given more than once (txtar Key-value 4,
 * `duplicate-property`), the promise is read against the store with
 * every earlier occurrence deleted: what is printed for the store as
 * given has to be a subset of what is printed for that one.
 *
 * Three stores, in store order (`so`). Each memo has instructions (so
 * is in an answer unless absent) and a `state`. An earlier occurrence of
 * `name` or `state` may hold any value, the last one's included.
 *
 * Every value here is valid, so a name is only ever missing, never
 * broken.
 */
// HIDE: State Enabled Disabled
module problems
open util/ordering[St] as so

abstract sig State {}
one sig Enabled, Disabled extends State {}

sig SName {}
sig St {
  name: lone SName,         // the last occurrence of `name`
  nameEarlier: lone SName
}
sig M {
  store: one St,
  state: lone State,        // the last occurrence of `state`
  stateEarlier: lone State
}
fact {
  all s: St | some s.nameEarlier implies some s.name
  all m: M | some m.stateEarlier implies some m.state
}

// Pragmas, Absent memos
pred enabledAs[st: lone State] { st != Disabled }

// `store` and `duplicate-store`: `duplicates` omits the earlier of two
// stores with one name. `nm` is the name of each store, `out` the
// stores omitted.
pred duplicates[out: set St, nm: St -> lone SName] {
  all s: St | s in out iff
    (no s.nm or some t: so/nexts[s] - out | some s.nm and t.nm = s.nm)
}
// The stores each reading omits: with every earlier occurrence
// deleted, and as given.
abstract sig Reading { out: set St }
one sig Last, Given extends Reading {}
fact {
  duplicates[Last.out, name]
  duplicates[Given.out, givenName]
}

fun lastPrinted: set M { { m: M | m.store not in Last.out and enabledAs[m.state] } }

// `duplicate-property` omits nothing, and the property takes its last
// occurrence, so the earlier ones never count.
fun givenName: St -> lone SName { name }
fun givenPrinted: set M { { m: M | m.store not in Given.out and enabledAs[m.state] } }

// Store problems: the promise, for `state` and `name` given twice
assert promise {
  givenPrinted in lastPrinted
}
check promise for 3 but exactly 3 St

// Store problems, `duplicate-store`: the last store with a name stays
assert lastNamedStoreStays {
  all s: St | some s.name and (no t: so/nexts[s] | t.name = s.name) implies s not in Last.out
}
check lastNamedStoreStays for 3 but exactly 3 St

// Not vacuous: a printed memo whose earlier `state` differs from the
// last one.
run stateTwiceDiffers {
  some m: givenPrinted | some m.stateEarlier and m.stateEarlier != m.state
} for 3 but exactly 3 St
