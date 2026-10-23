/*
 * Instances of output.als for the Go implementation to answer: R holds
 * which scopes the model finds narrower than which (Scope 2). `export`
 * turns them into conformance/alloy.
 */
module instances/output
open output

one sig R { nar: Scope -> Scope }
fact {
  R.nar = { s, t: Scope | narrower[s, t] }
  all c: Clause | some c.ccs
}

run any { some Scope } for 3 but 3 Scope
run sets { some c: Constraint | c.shape = SetOf and c.op = Eq } for 3 but 3 Scope
run globs { some g: Glob | g in Constraint.vals } for 3 but 3 Scope
run narrow { some disj s, t: Scope | narrower[s, t] } for 3 but 3 Scope
run notNarrow { some s, t: Scope | not narrower[s, t] } for 3 but 3 Scope
