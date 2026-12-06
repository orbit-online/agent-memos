/*
 * spec/memo.md Merging stores 1 to 6, Documentation 1 to 4, Linting
 * (unfit-documentation), Listings 5:
 * what a call's notification, types and documentation are when several
 * stores type, inject and document the same attribute names.
 *
 * A value is an atom: it reads the same as another exactly when it is
 * that atom. A documented set is the set of its members' atoms, so two sets
 * read the same when they have the same members, and a value that
 * isn't a set is the set of itself (Filters). Documentation is an atom
 * too: two documentations differ in some byte when they are different
 * atoms.
 *
 * Types: `string`, `number`, and any number of types the query
 * language doesn't have (`unknown-type`). Every value fits `string`; which
 * fit `number` is open. A glob is a value only documentation has: a
 * notification has none, since every byte of its values is literal.
 *
 * What a store has is what remains after the problems the model doesn't
 * cover: a broken type (`property`) is gone, and so is a static value
 * with a broken value.
 *
 * Every attribute name here is one that doesn't start with `@`
 * (Principle).
 */
// HIDE: Doc Type Str Num
module merging
open util/ordering[Store] as so

sig Name {}

abstract sig Type {}
one sig Str, Num extends Type {}
sig UnknownType extends Type {}

sig Value { fits: set (Str + Num) }
sig Glob in Value {}
fact { all v: Value | Str in v.fits }

sig Doc {}

sig Store {
  types: Name -> lone Type,
  static: Name -> Value,
  // What the injector writes (Injectors 3 and 4).
  written: Name -> Value,
  nameDoc: Name -> lone Doc,
  // The value documentation in effect after the store (`merge`).
  kept: Line -> Value
}
// Injectors 6, 7
sig Failed in Store {}

// A line of value documentation (Documentation 3).
sig Line { st: one Store, ln: one Name, members: set Value, doc: one Doc }

// `prefixed` holds the attribute names of malformed explicit attributes
// written as an attribute name and then `=`, such as `NAME=` (Merging
// stores 4).
one sig Call { explicit: Name -> Value, prefixed: set Name }

fact setup {
  // Documentation 2
  all disj a, b: Line | a.st = b.st and a.ln = b.ln implies no a.members & b.members
  no (Store.(static + written) + Call.explicit).Glob
}

// Injectors 6, 7
fun sourced[s: Store]: Name -> Value {
  s.static + ((s in Failed) implies none -> none else s.written)
}
// Typing, `untyped`. Documentation is never `untyped`.
fun own[s: Store]: Name -> Value { s.types.Type <: sourced[s] }

// Merging stores 1
fun claimants[n: Name]: set Store { { s: Store | some s.types[n] } }
// Merging stores 2
fun lastClaimant[n: Name]: lone Store { so/max[claimants[n]] }
// Merging stores 2 and 3
fun typeOf[n: Name]: one Type {
  (some claimants[n]) implies lastClaimant[n].types[n] else Str
}
// Store problems, `unknown-type`
fun omittedNames: set Name { { n: Name | typeOf[n] in UnknownType } }

// Notifications 3
fun fitting[r: Name -> Value]: Name -> Value {
  { n: Name - omittedNames, v: Value | n -> v in r and typeOf[n] in v.fits }
}

// Merging stores 4
fun passed: set Name { Call.explicit.Value + Call.prefixed }
fun explicitN: Name -> Value { fitting[Call.explicit] }

// Merging stores 2. An attribute name no store claims has no injected
// attribute: Typing makes each `untyped`.
fun injectedN: Store -> Name -> Value {
  { s: Store, n: Name - passed, v: Value |
      n -> v in fitting[own[s]] and (some claimants[n] implies s = lastClaimant[n]) }
}

fun notification: Name -> Value { explicitN + Store.injectedN }

// Merging stores: the attributes with one attribute name are all
// injected by one store or all explicit
assert ownership {
  all n: Name | let by = { s: Store | some s.injectedN[n] } |
    (no explicitN[n] or no by) and lone by
}
check ownership for 3 but 2 Line

// Types: one type per attribute name; an `unknown-type` name (Merging
// stores 1, Store problems) is left out of the notification
assert oneTypeEach {
  all n: Name | one typeOf[n]
  all n: notification.Value | typeOf[n] in Str + Num
}
check oneTypeEach for 3 but 2 Line

// Merging stores 1 and 2: only the last claimant injects. Holds by
// construction.
assert lastClaimantDecides {
  all n: Name, s: Store | some claimants[n] and some s.injectedN[n] implies s = lastClaimant[n]
}
check lastClaimantDecides for 3 but 2 Line

// Merging stores 3, with Typing `untyped`
assert unclaimedIsString {
  all n: Name | no claimants[n] implies
    (notification[n] = Call.explicit[n] and no Store.injectedN[n])
}
check unclaimedIsString for 3 but 2 Line

// Merging stores 4: passing `NAME=` alone removes the injected
// attributes of NAME
assert emptyValueRemoves {
  all n: Name | n in Call.prefixed and no Call.explicit[n] implies no notification[n]
}
check emptyValueRemoves for 3 but 2 Line

// Merging stores 6, `retyped`
fun prevClaimant[s: Store, n: Name]: lone Store { so/max[so/prevs[s] & claimants[n]] }
fun retyped: Store -> Store -> Name {
  { p, s: Store, n: Name | s in claimants[n] and p = prevClaimant[s, n] and p.types[n] != s.types[n] }
}
// Merging stores 6: without a `retyped`, every claimant has the type the
// call uses (2)
assert noRetypedMeansOneType {
  all n: Name | no retyped.n implies (all s: claimants[n] | s.types[n] = typeOf[n])
}
check noRetypedMeansOneType for 3 but 2 Line

// Merging stores 5, for values. Documenting claims nothing because
// `claimants` looks only at `types`. `kept` after a store holds its own
// lines and, of the earlier ones, the members it neither documents nor
// ignores.
pred resets[s: Store, n: Name] { some p: Store | p -> s -> n in retyped }
fact merge {
  all s: Store | s.kept = { l: Line, v: Value | v in l.members and
    (l.st = s or (l -> v in so/prev[s].kept and not resets[s, l.ln]
                  and no m: Line | m.st = s and m.ln = l.ln and v in m.members)) }
}
fun keptAll: Line -> Value { so/last.kept }

// Linting, unfit-documentation. Of the types with globs (Types), the
// model has only `string`. `listedLines` leaves out the values of names
// that `unknown-type` omits.
pred broken[l: Line] {
  some v: l.members | typeOf[l.ln] not in v.fits or (v in Glob and typeOf[l.ln] != Str)
}
fun listedLines: Line -> Value {
  { l: Line, v: Value | l -> v in keptAll and l.ln not in omittedNames }
}
// Listings 5, Documentation 3 and 4. A glob is documented as its own
// atom.
fun valueDocs[n: Name, v: Value]: set Doc { { l: listedLines.v | l.ln = n }.doc }

// Documentation 2
assert oneDocPerValueInStore {
  all s: Store, n: Name, v: Value | lone { l: Line | l.st = s and l.ln = n and v in l.members }.doc
}
check oneDocPerValueInStore for 2 but 2 Line

// Merging stores 5: one documentation per value after merging
assert oneDocPerValueMerged {
  all n: Name, v: Value | lone valueDocs[n, v]
}
check oneDocPerValueMerged for 3 but 2 Line
// Merging stores 5: a set of two values, then a later store that
// documents one of them, and each value listed with different
// documentation
run laterValueReplacesSetMember {
  some disj l, m: Line, disj a, b: Value | l.members = a + b and m.members = a
    and l.ln = m.ln and m.st in so/nexts[l.st] and l.ln not in omittedNames
    and valueDocs[l.ln, a] = m.doc and valueDocs[l.ln, b] = l.doc and l.doc != m.doc
} for 3 but 2 Line

// Merging stores 5: a retype, for values
assert retypeIgnoresEarlier {
  all l: keptAll.Value, s: Store | resets[s, l.ln] implies l.st in s + so/nexts[s]
}
check retypeIgnoresEarlier for 3 but 3 Line

// Merging stores 5: a claim with the same type, for values
assert sameTypeKeepsValueDocs {
  all l: Line, v: l.members | (no m: Line | m.st in so/nexts[l.st] and m.ln = l.ln and v in m.members)
    and (no r: so/nexts[l.st] | resets[r, l.ln]) implies l -> v in keptAll
}
check sameTypeKeepsValueDocs for 3 but 3 Line

// Linting, `unfit-documentation`: listed like any other documentation
assert brokenIsListed {
  all l: keptAll.Value | broken[l] and l.ln not in omittedNames implies l in listedLines.Value
}
check brokenIsListed for 3 but 3 Line

// Merging stores 6, `redocumented`, naming both stores (Store
// problems). A store replaces the documentation in effect before it,
// which a store in between may already have replaced.
fun redocumented: Store -> Store {
  { p, s: Store | some l, m: Line | m.st = s and l.st = p
      and some so/prev[s].kept[l] & m.members
      and not resets[s, m.ln] and l.ln = m.ln and l.doc != m.doc }
}
// The same for the documentation of an attribute name: what it replaces
// is that of the last earlier store that documents the name, unless a
// retype since has made it ignored.
fun nameDocBefore[s: Store, n: Name]: lone Store {
  so/max[{ t: so/prevs[s] | some t.nameDoc[n]
           and no r: so/nexts[t] & so/prevs[s] | resets[r, n] }]
}
fun redocumentedName: Store -> Store {
  { p, s: Store | some n: Name | some s.nameDoc[n] and p = nameDocBefore[s, n]
      and not resets[s, n] and p.nameDoc[n] != s.nameDoc[n] }
}

// Merging stores 6: documenting X, then Y, then Y is one `redocumented`
run oneReportPerChange {
  some disj p, q, s: Store, disj l, m, k: Line, v: Value |
    q in so/nexts[p] and s in so/nexts[q] and l.st = p and m.st = q and k.st = s
    and l.ln = m.ln and m.ln = k.ln and l.members = v and m.members = v and k.members = v
    and l.doc != m.doc and m.doc = k.doc and no retyped
    and redocumented = p -> q
} for 3 but 3 Line

// Merging stores 5 and 6: without `redocumented` or `retyped`, every
// store documents as the merged result does, so comparing each store
// with the one it replaces misses no difference
assert noRedocumentedMeansOneDoc {
  (no redocumented and no redocumentedName and no retyped) implies {
    all l: Line, v: l.members | l -> v in so/last.kept or
      (some m: Line | m.ln = l.ln and v in m.members and m.doc = l.doc and m -> v in so/last.kept)
    all s: Store, n: Name | some s.nameDoc[n] implies
      s.nameDoc[n] = so/max[{ t: Store | some t.nameDoc[n] }].nameDoc[n]
  }
}
check noRedocumentedMeansOneDoc for 3 but 3 Line

// Merging stores 5, for attribute names, and the `unknown-type` row of
// Store problems.
fun nameDocStore[n: Name]: lone Store {
  so/max[{ s: Store | some s.nameDoc[n] and no r: so/nexts[s] | resets[r, n] }]
}
fun nameDocOf[n: Name]: lone Doc {
  (n in omittedNames) implies none else nameDocStore[n].nameDoc[n]
}
// Merging stores 5: a store that documents a name without typing it
// gives the name its documentation
assert lastDocumenterWins {
  all n: Name - omittedNames, s: Store |
    (some s.nameDoc[n] and no s.types[n] and no t: so/nexts[s] | some t.nameDoc[n] or resets[t, n])
      implies nameDocOf[n] = s.nameDoc[n]
}
check lastDocumenterWins for 3 but 1 Line

// Merging stores 5: a claim with the same type, for names
assert sameTypeKeepsNameDoc {
  all n: Name - omittedNames, s: Store |
    (some s.nameDoc[n] and some so/nexts[s] & claimants[n]
     and no t: so/nexts[s] | some t.nameDoc[n] or resets[t, n])
      implies nameDocOf[n] = s.nameDoc[n]
}
check sameTypeKeepsNameDoc for 3 but 1 Line

// Merging stores 5: a retype, for names
assert retypeClearsNameDoc {
  all n: Name, s: Store | resets[s, n] implies nameDocStore[n] in s + so/nexts[s]
}
check retypeClearsNameDoc for 3 but 1 Line

// Merging stores 5: a retype by a store that documents nothing leaves
// the name undocumented
run retypeLeavesNoNameDoc {
  some n: Name, s, t: Store | s in claimants[n] & so/prevs[t] and some s.nameDoc[n]
    and resets[t, n] and no t.nameDoc[n] and no nameDocOf[n]
} for 3 but 1 Line
