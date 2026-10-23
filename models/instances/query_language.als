/*
 * Instances of query_language.als for the Go implementation to answer:
 * R holds which filters cover and overlap which notifications, as the
 * model decides. `export` turns them into conformance/alloy.
 */
module instances/query_language
open query_language

one sig R { cov: Filter -> Notif, ovl: Filter -> Notif }
fact {
  R.cov = { f: Filter, n: Notif | covers[f, n] }
  R.ovl = { f: Filter, n: Notif | overlaps[f, n] }
  // Instances worth answering: no empty filters, no two equal
  // notifications.
  all f: Filter | some f.cs
  all disj n, m: Notif | n.a != m.a
}

run any { some Filter and some Notif } for 3 but 2 Filter, 2 Notif, 2 Name
run ordered { some c: Constraint | c.op in ordering } for 3 but 2 Filter, 2 Notif, 2 Name
run globs { some g: Glob | some g.matches and some c: Constraint | g in c.vals } for 3 but 2 Filter, 2 Notif, 2 Name
run sets { some c: Constraint | c.shape = SetOf } for 3 but 2 Filter, 2 Notif, 2 Name
run multi { some n: Notif, nm: Name | #n.a[nm] > 1 } for 3 but 2 Filter, 2 Notif, 2 Name
run covered { some R.cov } for 3 but 2 Filter, 2 Notif, 2 Name
run overlapOnly { some f: Filter, n: Notif | overlaps[f, n] and not covers[f, n] } for 3 but 2 Filter, 2 Notif, 2 Name
run neither { some f: Filter, n: Notif | not overlaps[f, n] } for 3 but 2 Filter, 2 Notif, 2 Name
run uncovered { some f: Filter, n: Notif | not covers[f, n] and n.a.Value = f.cs.name } for 3 but 2 Filter, 2 Notif, 2 Name
