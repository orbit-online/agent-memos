/*
 * spec/encodings/txtar.md: the marker-line escape (Free-form, Key-value
 * 1) and entry-name problems (Entry names 2 and 4, Problems).
 */
// RENDER: D=- S=␣ W=⇥ B=\\ X=x EStore=store/ EGo=go/ EInstr=instructions/ EAt=@a/
// HIDE: Ch D S W B X Elem EStore EGo EInstr EAt
module txtar
open lines
open util/ordering[Entry] as eo

// ---------------------------------------------------------------------
// Lines. A line is a sequence of byte classes: `-`, space (0x20), every
// other White_Space byte (tab included), `\`, and anything else.

abstract sig Ch {}
one sig D, S, W, B, X extends Ch {}

sig Line { cs: seq Ch }

pred marker[s: seq Ch] { lines/marker[s, D, S, S + W] }

// "A line made of one or more `\` and then a marker line"
pred escapedMarker[s: seq Ch] {
  s[0] = B
  some k: s.inds | k >= 1 and (all i: s.inds | i < k implies s[i] = B) and marker[s.subseq[k, sub[#s, 1]]]
}

// Reading free-form text or a here-document: such a line "loses one `\`".
pred readLine[w, r: seq Ch] {
  escapedMarker[w] implies r = w.rest else r = w
}
// Writing: the inverse an encoder needs, one more `\` on such lines and
// on marker lines.
pred writeLine[r, w: seq Ch] {
  (marker[r] or escapedMarker[r]) implies (w = r.insert[0, B]) else w = r
}

// Text with a marker line in it now has a txtar form: the written line
// is never a marker line, and reading it gives the line back.
assert escapeRoundTrips {
  all r, w: Line | #r.cs < 9 and writeLine[r.cs, w.cs] implies (not marker[w.cs] and readLine[w.cs, r.cs])
}
check escapeRoundTrips for 3 but 9 seq, 5 int

// Reading is one to one: two written lines that read the same are the
// same line.
assert readingIsInjective {
  all w1, w2, r: Line | readLine[w1.cs, r.cs] and readLine[w2.cs, r.cs] and not marker[w1.cs] and not marker[w2.cs]
    implies w1.cs = w2.cs
}
check readingIsInjective for 3 but 9 seq, 5 int

// Key-value 1: WORD is "one or more bytes other than space (0x20), tab
// (0x09) and line feed (0x0A)". A WORD line is never a marker line or an
// escaped one, so the end of a here-document is never in doubt. Tab is
// in W, so the lines checked here include every WORD line.
assert wordIsNeverMarker {
  all l: Line | (some l.cs and S not in l.cs.elems) implies not (marker[l.cs] or escapedMarker[l.cs])
}
check wordIsNeverMarker for 3 but 9 seq, 5 int

// ---------------------------------------------------------------------
// Entry-name problems.
//
// Entries are named from a small vocabulary: the store section `store`,
// the slug `go`, the memo section `instructions`, and the author element
// `@a`.

abstract sig Elem {}
one sig EStore, EGo, EInstr, EAt extends Elem {}

sig Entry { name: seq Elem }
fact {
  all e: Entry {
    some e.name and not e.name.hasDups
    // Every entry but an author's is a section this spec defines: the
    // store section `store`, or `go/instructions`.
    not atEntry[e] implies (e.name = 0 -> EStore or e.name = 0 -> EGo + 1 -> EInstr)
  }
}

pred atEntry[e: Entry] { EAt in e.name.elems }
pred twice[e1, e2: Entry] { e1 != e2 and e1.name = e2.name }
// `a` beside `a/b`: e1's name is a proper prefix of e2's.
pred beside[e1, e2: Entry] {
  #e1.name < #e2.name and e1.name = e2.name.subseq[0, sub[#e1.name, 1]]
}

// The slug an entry name starts with, when it has one: `SLUG/...` with
// SLUG neither a store section nor an `@` element (Entry names 3 and 4).
fun slugOf[e: Entry]: lone Elem {
  { s: Elem | #e.name >= 2 and e.name[0] = s and s not in EStore + EAt }
}

// Entry names 2: "When an entry name appears more than once, the
// implementation uses the last entry. Earlier entries with that name
// are not checked." Entries are in file order (`eo`).
fun taken[es: set Entry]: set Entry {
  { e: es | no f: es | twice[e, f] and f in eo/nexts[e] }
}

// Problems. `duplicate-entry`: "Nothing." `entry`, for `a` beside
// `a/b`: "those of the two that are `@` entries, if any; otherwise the
// memo `a` when `a` is a store section; otherwise both." The vocabulary
// has no non-`@` pair, so only the first case is reachable here.
fun leftOut[es: set Entry]: set Entry {
  { e: taken[es] | some a, b: taken[es] | beside[a, b] and e in a + b and
      (some (a + b) & { x: Entry | atEntry[x] }
        implies atEntry[e]
        else (a.name = 0 -> EStore implies some slugOf[e] and slugOf[e] = a.name[0]
              else e in a + b)) }
}

// An `@` entry, given twice or beside another entry, never costs an
// entry that isn't one. Under the old rows `go/@a` given twice cost
// the memo `go`.
assert atNeverCostsMore {
  all es: set Entry | no e: leftOut[es] | not atEntry[e]
}
check atNeverCostsMore for 4 but 3 seq

// Every name in a store keeps exactly one entry, its last.
assert lastEntryKept {
  all es: set Entry, e: es | one t: taken[es] | t.name = e.name and no x: eo/nexts[t] & es | x.name = e.name
}
check lastEntryKept for 4 but 3 seq

// `go/@a` given twice beside `go/instructions`: the memo keeps its
// instructions.
run atTwiceBesideMemo {
  some disj e, f, g: Entry |
    twice[e, f] and atEntry[e] and slugOf[e] = EGo and
    g.name = 0 -> EGo + 1 -> EInstr and g in taken[Entry] - leftOut[Entry]
} for 4 but 3 seq
