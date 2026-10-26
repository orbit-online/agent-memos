/*
 * spec/memo.md: Scope 2 to 5.
 *
 * Builds on query_language.als: constraints, values, globs and
 * satisfaction are the query language's.
 *
 * Abstractions (see README.md):
 * - A clause is a set of constraints, a scope a sequence of clauses in
 *   the order of the memo's filters (Scope 5).
 * - Scope 2 expands each `=` set constraint into one clause per member.
 *   The model allows at most one `=` set constraint per clause, so a
 *   clause's expansions are its set's members (or the clause itself).
 * - Two constraints are the same (Scope 2) when they have the same
 *   attribute name and operator and their values read the same: as
 *   sets of patterns, a single value reading as a set of one (query
 *   language, Filters).
 */
// HIDE: Op Shape Eq Ne Lt Le Gt Ge Single SetOf
module output
open query_language

sig Clause { ccs: set Constraint }
sig Scope { clauses: seq Clause }
fact { all s: Scope | not s.clauses.hasDups }

// The pick of a clause with no `=` set constraint: its one expansion is
// the clause itself.
one sig NoPick extends Pattern {}
fact { no NoPick.matches and no vals.NoPick }

fact atMostOneEqSetPerClause {
  all c: Clause | lone k: c.ccs | k.op = Eq and k.shape = SetOf
}

fun eqSet[c: Clause]: lone Constraint { { k: c.ccs | k.op = Eq and k.shape = SetOf } }

// The expansions of a clause, each named by the member it picks (or by
// the clause's own constraints when it has no `=` set constraint).
fun picks[c: Clause]: set Pattern {
  some eqSet[c] implies eqSet[c].vals else NoPick
}
// Whether the expansion of `c` picking `p` holds the constraint `k`,
// written as `d` would be after `d`'s own expansion picking `q`: same
// attribute name, same operator, values that read the same.
pred holds[c: Clause, p: Pattern, n: Name, o: Op, v: set Pattern] {
  (some k: c.ccs - eqSet[c] | k.name = n and k.op = o and k.vals = v)
  or (some eqSet[c] and eqSet[c].name = n and o = Eq and v = p)
}
// Scope 2: "the check finds a scope narrower than another when each of
// its clauses has all the constraints of some clause of the other".
pred clauseNarrower[c: Clause, p: Pattern, d: Clause, q: Pattern] {
  all k: d.ccs - eqSet[d] | holds[c, p, k.name, k.op, k.vals]
  some eqSet[d] implies holds[c, p, eqSet[d].name, Eq, q]
}
pred expansion[c: Clause, p: Pattern] { p in picks[c] }
pred narrower[s, t: Scope] {
  all c: s.clauses.elems, p: picks[c] |
    some d: t.clauses.elems, q: picks[d] | clauseNarrower[c, p, d, q]
}

// What a scope means: a single-valued notification satisfies a clause
// when it satisfies every constraint in it, and a scope when it
// satisfies one of its clauses (Scope 5, ` | `).
pred clauseHolds[c: Clause, n: Notif] {
  all k: c.ccs | some x: n.a[k.name] | sat[k, x]
}
pred scopeHolds[s: Scope, n: Notif] { some c: s.clauses.elems | clauseHolds[c, n] }
// Scope 2: "A scope is narrower than another ... when it applies only
// where the other applies too."
pred meansNarrower[s, t: Scope] {
  all n: Notif | singleValued[n] and scopeHolds[s, n] implies scopeHolds[t, n]
}

// ---------------------------------------------------------------------

// Scope 2: the check on the constraints finds only what is true of
// their meaning ("Narrower is checked on the constraints, not on what
// they match"), never the other way round.
assert narrowerIsSound {
  all s, t: Scope | narrower[s, t] implies meansNarrower[s, t]
}
check narrowerIsSound for 4 but 2 Scope

// Scope 2 and Order 2 use narrower as an order: it is transitive.
assert narrowerIsTransitive {
  all s, t, u: Scope | narrower[s, t] and narrower[t, u] implies narrower[s, u]
}
check narrowerIsTransitive for 4 but 3 Scope

// Scope 2: "every scope [is narrower] than `general`". Scope 5: "A scope
// with one empty clause is written `general`."
assert everythingNarrowerThanGeneral {
  all s, g: Scope | (g.clauses.elems.ccs = none and one g.clauses.elems) implies narrower[s, g]
}
check everythingNarrowerThanGeneral for 4 but 2 Scope

// Scope 2: "`topic=memos` [is narrower] than `topic={memos,nix}`".
assert setExample {
  all s, t: Scope, a, b: Value |
    (one s.clauses and one t.clauses and a != b
     and one s.clauses.elems.ccs and one t.clauses.elems.ccs
     and s.clauses.elems.ccs.op = Eq and s.clauses.elems.ccs.shape = Single
     and s.clauses.elems.ccs.vals = a
     and t.clauses.elems.ccs.op = Eq and t.clauses.elems.ccs.shape = SetOf
     and t.clauses.elems.ccs.vals = a + b
     and s.clauses.elems.ccs.name = t.clauses.elems.ccs.name)
    implies (narrower[s, t] and not narrower[t, s])
}
check setExample for 4 but 2 Scope

// Scope 4: "A clause is dropped when, taken as a scope of its own, it is
// narrower than another clause of the same scope. When two clauses are
// each narrower than the other, the clause of the later filter is
// dropped." Dropping keeps the scope's meaning (absorption law).
pred clauseNarrowerAll[c, d: Clause] {
  all p: picks[c] | some q: picks[d] | clauseNarrower[c, p, d, q]
}
fun kept[s: Scope]: set Clause {
  { c: s.clauses.elems |
      no d: s.clauses.elems - c |
        clauseNarrowerAll[c, d]
        and (not clauseNarrowerAll[d, c] or s.clauses.idxOf[d] < s.clauses.idxOf[c]) }
}
assert absorptionKeepsMeaning {
  all s: Scope, n: Notif |
    singleValued[n] implies (scopeHolds[s, n] iff some c: kept[s] | clauseHolds[c, n])
}
check absorptionKeepsMeaning for 3 but 1 Scope

// Scope 4 drops every clause narrower than an empty one, so a scope
// with an empty clause keeps only that clause.
assert emptyClauseLeavesItself {
  all s: Scope | (some c: s.clauses.elems | no c.ccs) implies (one kept[s] and no kept[s].ccs)
}
check emptyClauseLeavesItself for 4 but 1 Scope

// Scope 3: "Two scopes are the same when each is narrower than the
// other." Same scopes mean the same.
assert sameScopesMeanTheSame {
  all s, t: Scope | narrower[s, t] and narrower[t, s] implies
    (all n: Notif | singleValued[n] implies (scopeHolds[s, n] iff scopeHolds[t, n]))
}
check sameScopesMeanTheSame for 3 but 2 Scope

// Scope 2: "Narrower is checked on the constraints, not on what they
// match", so globs, `!=` and ordering constraints are only compared for
// sameness, and a scope can be narrower in meaning without the check
// finding it. Example: `date>V` means narrower than `date>=V` (any
// value above V is at least V), and the check doesn't find it.
assert orderingOnlyComparedForSameness {
  all s, t: Scope, v: Value |
    (one s.clauses and one t.clauses
     and one s.clauses.elems.ccs and one t.clauses.elems.ccs
     and s.clauses.elems.ccs.name = t.clauses.elems.ccs.name
     and s.clauses.elems.ccs.op = Gt and t.clauses.elems.ccs.op = Ge
     and s.clauses.elems.ccs.vals = v and t.clauses.elems.ccs.vals = v)
    implies not narrower[s, t]
}
check orderingOnlyComparedForSameness for 3 but 2 Scope

// Narrower is reflexive (Scope 3: a scope is the same as itself). Found
// by the Go implementation's differential test: without the parentheses
// in `holds`, `or` fell inside `some k`, which is false for a clause
// whose only constraint is its `=` set.
assert narrowerIsReflexive { all s: Scope | narrower[s, s] }
check narrowerIsReflexive for 4 but 2 Scope
