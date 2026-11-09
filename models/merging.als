/*
 * spec/memo.md Merging stores 1 to 6, Documentation 1 to 5, Linting
 * (unfit-documentation), Listings 5:
 * what a call's notification, types and documentation are when several
 * stores type, inject and document the same attribute names.
 *
 * Stores are in store order (`so`). A value is an atom (README,
 * Abstractions): it reads the same as another exactly when it is that
 * atom. A documented set is the set of its members' atoms, so two sets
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
 * cover: a broken type or one for an `@` attribute name (`property`) is
 * gone, and so is a static value with a broken value.
 */
// HIDE: Doc Type Str Num
module merging
open util/ordering[Store] as so

abstract sig Name {}
sig Plain extends Name {}
// An attribute name that starts with `@` (Extensions).
sig At extends Name {}

abstract sig Type {}
one sig Str, Num extends Type {}
sig UnknownType extends Type {}

sig Value { fits: set (Str + Num) }
sig Glob in Value {}
fact { all v: Value | Str in v.fits }

sig Doc {}

sig Store {
  // Typing: "A store types an attribute name at most once." Typing:
  // "An attribute name that starts with `@` has no type in a store".
  types: Plain -> lone Type,
  static: Name -> Value,
  // What the injector writes, as attributes (Injectors 3 and 4).
  written: Name -> Value,
  // Documentation 3: "A store documents an attribute name at most
  // once".
  nameDoc: Name -> lone Doc,
  // The value documentation in effect after the store (`merge`).
  kept: set Line
}
// Stores whose injector failed or was refused (Injectors 6, 7).
sig Failed in Store {}

// A line of value documentation: the attribute name, the value as a
// set of members (Documentation 4), the documentation.
sig Line { st: one Store, ln: one Name, members: set Value, doc: one Doc }

// The extension the implementation has, by the `@` attribute names it
// defines.
one sig Ext { defines: set At }

// The call: its well-formed explicit attributes, and the attribute
// names of its malformed explicit attributes whose written attribute
// "starts with an attribute name (Notifications 1) and then `=`"
// (Merging stores 4), such as `NAME=`.
one sig Call { explicit: Name -> Value, prefixed: set Name }

fact setup {
  // Documentation 3: "values that read the same at most once".
  all disj a, b: Line | a.st = b.st and a.ln = b.ln implies a.members != b.members
  // A notification has no globs.
  no (Store.(static + written) + Call.explicit).Glob
}

// ---------------------------------------------------------------------
// Merging, as the rules say it.

// Injectors 6, 7: "A failed injector injects no attributes, not even
// those it wrote." "A refused injector injects no attributes." Injectors
// 4: "Without an extension that defines its attribute name, a line
// whose attribute name starts with `@` is ignored".
fun sourced[s: Store]: Name -> Value {
  s.static + ((s in Failed) implies none -> none else (Plain + Ext.defines) <: s.written)
}
// Typing: an attribute with a name the store doesn't type is
// `untyped`, omitted, except for an `@` attribute name. Documentation is
// never `untyped`.
fun own[s: Store]: Name -> Value { (s.types.Type + At) <: sourced[s] }

// 1: "A store claims each attribute name it types".
fun claimants[n: Name]: set Store { { s: Store | some s.types[n] } }
// 2: "The last claimant of an attribute name is the last store that
// claims it, in store order".
fun lastClaimant[n: Name]: lone Store { so/max[claimants[n]] }
// 2: "The type of the attribute name and its injected attributes are
// those of the last claimant." 3: "An attribute name that no store claims has the type
// `string`."
fun typeOf[n: Name]: one Type {
  (some claimants[n]) implies lastClaimant[n].types[n] else Str
}
// `unknown-type`, omitted: "When the store is the last claimant of the
// attribute name ...: the attribute name, that is, every filter that
// constrains it, every attribute with it, and the documentation of it
// and of its values."
fun omittedNames: set Name { { n: Name | typeOf[n] in UnknownType } }

// Notifications 3: a value that doesn't fit the type of its attribute
// name makes the attribute malformed, and it is omitted.
fun fitting[r: Name -> Value]: Name -> Value {
  { n: Name - omittedNames, v: Value | n -> v in r and typeOf[n] in v.fits }
}

// 4: "For each attribute name the call passes, the explicit attributes
// with that attribute name replace the injected attributes of the last
// claimant. A malformed explicit attribute whose written attribute
// starts with an attribute name ... and then `=` replaces them too."
fun passed: set Name { Call.explicit.Value + Call.prefixed }
fun explicitN: Name -> Value { fitting[Call.explicit] }

// 2: "its injected attributes are those of the last claimant. When the
// last claimant has no attribute with that attribute name, the
// notification has none from any store". For an attribute name no
// store claims, the rules say nothing: no rule omits a store's
// attribute with it, so each store's counts. Only an `@` attribute
// name gets that far, since Typing makes any other `untyped`.
fun injectedN: Store -> Name -> Value {
  { s: Store, n: Name - passed, v: Value |
      n -> v in fitting[own[s]] and (some claimants[n] implies s = lastClaimant[n]) }
}

fun notification: Name -> Value { explicitN + Store.injectedN }

// ---------------------------------------------------------------------

// Ownership. Merging stores: "Stores are merged per attribute name: in
// a notification, the attributes with one attribute name are either all
// injected by exactly one store or all explicit."
//
// KNOWN: an `@` attribute name is never claimed (Typing; a type for one
// is `property`), so 2 and 4 don't decide its injected attributes. Two
// stores with a static value for one `@` attribute name both inject it,
// and an explicit attribute with that name doesn't replace them.
assert ownership {
  all n: Name | let by = { s: Store | some s.injectedN[n] } |
    (no explicitN[n] or no by) and lone by
}
check ownership for 3 but 2 Line expect 1

// The same, for the attribute names a store can type.
assert ownershipWithoutAt {
  all n: Plain | let by = { s: Store | some s.injectedN[n] } |
    (no explicitN[n] or no by) and lone by
}
check ownershipWithoutAt for 3 but 2 Line

// Types: "In a call, every attribute name has exactly one type." With
// `unknown-type` (1, "still claims the attribute name") the type is none
// of the query language's, and the attribute name is omitted: no
// attribute of the notification has it.
assert oneTypeEach {
  all n: Name | one typeOf[n]
  all n: notification.Value | typeOf[n] in Str + Num
}
check oneTypeEach for 3 but 2 Line

// 1: "A store with an `unknown-type` type ... still claims the attribute
// name", and 2: "When the last claimant has no attribute with that
// attribute name, the notification has none from any store, also when
// the injector of the last claimant failed or was refused." No earlier
// store's attribute is in a notification, whatever the last claimant
// has. Follows from 2 by construction.
assert lastClaimantDecides {
  all n: Plain, s: Store | some claimants[n] and some s.injectedN[n] implies s = lastClaimant[n]
}
check lastClaimantDecides for 3 but 2 Line

// 3: "An attribute name that no store claims has the type `string`":
// every explicit attribute with it is in the notification, and, with
// Typing's `untyped`, no injected one unless it starts with `@`.
assert unclaimedIsString {
  all n: Plain | no claimants[n] implies
    (notification[n] = Call.explicit[n] and no Store.injectedN[n])
}
check unclaimedIsString for 3 but 2 Line

// 4: passing `NAME=` alone (malformed: "A value is never empty", and
// Notifications 3 `topic=`) leaves the notification without NAME, so a
// caller can remove the injected attributes of a name.
assert emptyValueRemoves {
  all n: Name | n in Call.prefixed and no Call.explicit[n] implies no notification[n]
}
check emptyValueRemoves for 3 but 2 Line

// 6: "A store that claims an attribute name with a type other than that
// of the previous store that claims it is a problem (`retyped`)."
// Without one, every claimant has the type the call uses (2).
fun prevClaimant[s: Store, n: Name]: lone Store { so/max[so/prevs[s] & claimants[n]] }
fun retyped: Store -> Store -> Name {
  { p, s: Store, n: Name | s in claimants[n] and p = prevClaimant[s, n] and p.types[n] != s.types[n] }
}
assert noRetypedMeansOneType {
  all n: Plain | no retyped.n implies (all s: claimants[n] | s.types[n] = typeOf[n])
}
check noRetypedMeansOneType for 3 but 2 Line

// ---------------------------------------------------------------------
// Documentation of values, merged store by store.
//
// 5: "Documenting doesn't make a store claim the attribute name. The
// documentation of an attribute name, and of each value of it, is that
// of the last store that documents it; values that read the same
// ([Filters](#filters)) are one value. When a store claims an attribute
// name with a type other than that of the previous store that claims
// it, the documentation of the name and its values in the earlier
// stores is ignored." Documenting claims nothing by construction:
// `claimants` looks only at `types`.
//
// `kept` is the documentation in effect after each store: its own lines
// and the earlier ones it neither replaces nor ignores.
pred resets[s: Store, n: Name] { some p: Store | p -> s -> n in retyped }
fact merge {
  all s: Store | s.kept = { l: Line |
    l.st = s or (l in so/prev[s].kept and not resets[s, l.ln]
                 and no m: Line | m.st = s and m.ln = l.ln and m.members = l.members) }
}
fun keptAll: set Line { so/last.kept }

// Linting, unfit-documentation: "Documentation of a value that doesn't
// fit the type of its attribute name, or that is a glob of a type without
// globs (Types)" is valid, only likely unintended. Types: the types with
// globs are `string` and `path`. The `unknown-type` row omits
// the documentation of the values of an omitted name. Listings 5: "The
// documentation of an attribute name that starts with `@`, and of its
// values, is listed only through an extension that defines it".
pred broken[l: Line] {
  some v: l.members | typeOf[l.ln] not in v.fits or (v in Glob and typeOf[l.ln] != Str)
}
fun listedLines: set Line {
  { l: keptAll | l.ln not in omittedNames and l.ln not in At - Ext.defines }
}
// Listings 5: "An attribute is listed with the documentation of its
// value. ... The documentation of a value applies to every value that
// reads the same". Documentation 4: "The documentation of a set
// documents each of its members separately." Documentation 5: the
// documentation of a glob documents the glob, here its own atom.
fun valueDocs[n: Name, v: Value]: set Doc { { l: listedLines | l.ln = n and v in l.members }.doc }

// Documentation 3: "A store documents ... values that read the same at
// most once." Listings 5 lists an attribute "with the documentation of
// its value", one.
//
// KNOWN: `{a,b}` and `a` don't read the same (Filters), so one store
// may document both, and Documentation 4 makes both document `a`.
assert oneDocPerValueInStore {
  all s: Store, n: Name, v: Value | lone { l: Line | l.st = s and l.ln = n and v in l.members }.doc
}
check oneDocPerValueInStore for 2 but 2 Line expect 1

// The same after merging: in 5 "values that read the same ... are one
// value", so a later store's `a` keeps an earlier store's `{a,b}`, and
// `a` has two documentations to list.
//
// KNOWN: as oneDocPerValueInStore, across stores.
assert oneDocPerValueMerged {
  all n: Name, v: Value | lone valueDocs[n, v]
    or some s: Store | #{ l: Line | l.st = s and l.ln = n and v in l.members } > 1
}
check oneDocPerValueMerged for 3 but 2 Line expect 1

// 5: a retype ignores the earlier stores' documentation, so what
// remains comes from the last store that changed the type, or later.
assert retypeIgnoresEarlier {
  all l: keptAll, s: Store | resets[s, l.ln] implies l.st in s + so/nexts[s]
}
check retypeIgnoresEarlier for 3 but 3 Line

// 5: a claim with the type of the previous claimant clears nothing. A
// store's documentation of a value stays in effect when no later store
// documents a value that reads the same and none retypes the name.
assert sameTypeKeepsValueDocs {
  all l: Line | (no m: Line | m.st in so/nexts[l.st] and m.ln = l.ln and m.members = l.members)
    and (no r: so/nexts[l.st] | resets[r, l.ln]) implies l in keptAll
}
check sameTypeKeepsValueDocs for 3 but 3 Line

// Linting, unfit-documentation: broken documentation is valid, so no rule omits it: it
// is listed like any other, and it replaces earlier documentation.
assert brokenIsListed {
  all l: keptAll | broken[l] and l.ln not in omittedNames + (At - Ext.defines) implies l in listedLines
}
check brokenIsListed for 3 but 3 Line

// ---------------------------------------------------------------------
// `redocumented`. 6: "Documentation that replaces documentation in an
// earlier store (5) and differs from it in any byte is a problem
// (`redocumented`)." Store problems: "For a `retyped` or `redocumented`
// problem, it names both stores." Two readings of which earlier
// documentation a store's replaces:
//
// Stepwise: the documentation in effect before the store, which a
// store between them may already have replaced.
fun redocStepwise: Store -> Store {
  { p, s: Store | some l, m: Line | m.st = s and l.st = p and l in so/prev[s].kept
      and not resets[s, m.ln] and l.ln = m.ln and l.members = m.members and l.doc != m.doc }
}
// Every earlier: the documentation of every earlier store that reads
// the same and that no retype has made ignored.
fun redocEvery: Store -> Store {
  { p, s: Store | some l, m: Line | m.st = s and l.st = p and p in so/prevs[s]
      and l.ln = m.ln and l.members = m.members and l.doc != m.doc
      and no r: so/nexts[p] & (s + so/prevs[s]) | resets[r, l.ln] }
}
// 6: "Documentation that replaces documentation in an earlier store
// (5) and differs from it in any byte is a problem
// (`redocumented`)." The stepwise and every-earlier readings report the
// same pairs of stores.
//
// KNOWN: with `a` documented as X, then Y, then Y, the stepwise
// reading reports the first two stores, and the other also the first
// and the last.
assert redocumentedReadingsAgree { redocStepwise = redocEvery }
check redocumentedReadingsAgree for 3 but 3 Line expect 1

// The same two readings for the documentation of an attribute name.
// Stepwise: the documentation of the name in effect before the store,
// that of the last earlier store that documents it, unless a retype
// since has made it ignored.
fun nameDocBefore[s: Store, n: Name]: lone Store {
  so/max[{ t: so/prevs[s] | some t.nameDoc[n]
           and no r: so/nexts[t] & so/prevs[s] | resets[r, n] }]
}
fun redocNameStepwise: Store -> Store {
  { p, s: Store | some n: Name | some s.nameDoc[n] and p = nameDocBefore[s, n]
      and not resets[s, n] and p.nameDoc[n] != s.nameDoc[n] }
}
// Every earlier: every earlier store's documentation of the name that
// no retype has made ignored.
fun redocNameEvery: Store -> Store {
  { p, s: Store | some n: Name | p in so/prevs[s] and some s.nameDoc[n]
      and some p.nameDoc[n] and p.nameDoc[n] != s.nameDoc[n]
      and no r: so/nexts[p] & (s + so/prevs[s]) | resets[r, n] }
}
// KNOWN: as redocumentedReadingsAgree: with the name documented as X,
// then Y, then Y, the stepwise reading reports the first two stores,
// and the other also the first and the last.
assert redocumentedNameReadingsAgree { redocNameStepwise = redocNameEvery }
check redocumentedNameReadingsAgree for 3 but 0 Line expect 1

// Names disagree the way values do: the every-earlier reading reports
// each pair the stepwise one does, and its other pairs are those with a
// store between them that documents the same name or value, which the
// stepwise reading takes as the one replaced instead.
assert redocumentedReadingsDifferAlike {
  redocStepwise in redocEvery
  redocNameStepwise in redocNameEvery
  all p, s: Store | p -> s in redocEvery - redocStepwise implies
    some l, m: Line, q: so/nexts[p] & so/prevs[s] | l.st = p and m.st = s
      and l.ln = m.ln and l.members = m.members and l.doc != m.doc
      and some k: Line | k.st = q and k.ln = l.ln and k.members = l.members
  all p, s: Store | p -> s in redocNameEvery - redocNameStepwise implies
    some n: Name, q: so/nexts[p] & so/prevs[s] |
      some p.nameDoc[n] and some s.nameDoc[n] and p.nameDoc[n] != s.nameDoc[n]
      and some q.nameDoc[n]
}
check redocumentedReadingsDifferAlike for 3 but 3 Line

// ---------------------------------------------------------------------
// Documentation of attribute names. 5: the documentation of an
// attribute name is that of the last store that documents it, unless a
// later store retypes the name. The `unknown-type` row omits the
// documentation of an omitted name. Documentation 1: "A store may
// document an attribute name that starts with `@` ... like any other."
// Listings 5: it "is listed only through an extension that defines it".
fun nameDocStore[n: Name]: lone Store {
  so/max[{ s: Store | some s.nameDoc[n] and no r: so/nexts[s] | resets[r, n] }]
}
fun nameDocOf[n: Name]: lone Doc {
  (n in omittedNames) implies none else nameDocStore[n].nameDoc[n]
}
fun listedNameDoc[n: Name]: lone Doc {
  (n in At - Ext.defines) implies none else nameDocOf[n]
}

// An `@` attribute name documented by a store, with an extension that
// defines it, is listed with that documentation.
assert atNameDocListed {
  all n: At & Ext.defines | some Store.nameDoc[n] implies some listedNameDoc[n]
}
check atNameDocListed for 2 but 1 Line

// 5: "Documenting doesn't make a store claim the attribute name", and
// the last store that documents it decides: a store that documents a
// name without typing it still gives it its documentation, unless a
// later store retypes it.
assert lastDocumenterWins {
  all n: Name - omittedNames, s: Store |
    (some s.nameDoc[n] and no s.types[n] and no t: so/nexts[s] | some t.nameDoc[n] or resets[t, n])
      implies nameDocOf[n] = s.nameDoc[n]
}
check lastDocumenterWins for 3 but 1 Line

// 5: a claim with the type of the previous claimant clears nothing: the
// documentation of an earlier store stays when the later claimants keep
// the type and document nothing.
assert sameTypeKeepsNameDoc {
  all n: Name - omittedNames, s: Store |
    (some s.nameDoc[n] and some so/nexts[s] & claimants[n]
     and no t: so/nexts[s] | some t.nameDoc[n] or resets[t, n])
      implies nameDocOf[n] = s.nameDoc[n]
}
check sameTypeKeepsNameDoc for 3 but 1 Line

// 5: a retype clears the documentation of the name in the earlier
// stores, also when the retyping store documents it nowhere.
assert retypeClearsNameDoc {
  all n: Name, s: Store | resets[s, n] implies nameDocStore[n] in s + so/nexts[s]
}
check retypeClearsNameDoc for 3 but 1 Line

// The retype runs: a name documented by its first claimant and retyped
// by a later store that documents nothing has no documentation.
run retypeLeavesNoNameDoc {
  some n: Plain, s, t: Store | s in claimants[n] & so/prevs[t] and some s.nameDoc[n]
    and resets[t, n] and no t.nameDoc[n] and no nameDocOf[n]
} for 3 but 1 Line
