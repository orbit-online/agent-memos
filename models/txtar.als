/*
 * spec/encodings/txtar.md: the marker-line escape (Free-form, Key-value
 * 1) and entry-name problems (Entry names 2 and 4, Problems).
 */
// RENDER: D=- S=␣ B=\\ X=x EStore=store/ EGo=go/ EInstr=instructions/ EAt=@a/
// HIDE: Ch D S B X Elem EStore EGo EInstr EAt
module txtar

// ---------------------------------------------------------------------
// Lines. A line is a sequence of byte classes: `-`, space (and every
// other White_Space byte), `\`, and anything else.

abstract sig Ch {}
one sig D, S, B, X extends Ch {}

sig Line { cs: seq Ch }

// Layout 1: "A marker line starts with `-- `, ends with ` --`, and has
// text between the two. That text, with leading and trailing white space
// ... removed, is the entry's name. If nothing is left, the line is not a
// marker line."
pred marker[s: seq Ch] {
  #s >= 7
  s[0] = D and s[1] = D and s[2] = S
  let n = #s | s[sub[n, 3]] = S and s[sub[n, 2]] = D and s[sub[n, 1]] = D
  some i: s.inds | i >= 3 and i <= sub[#s, 4] and s[i] != S
}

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
// escaped one, so the end of a here-document is never in doubt.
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
// Entry names 2: twice, or `a` beside `a/b`
pred clash[e1, e2: Entry] {
  e1 != e2 and (e1.name = e2.name or e1.name = e2.name.subseq[0, sub[#e1.name, 1]])
}
pred twice[e1, e2: Entry] { e1 != e2 and e1.name = e2.name }

// The slug an entry name starts with, when it has one: `SLUG/...` with
// SLUG neither a store section nor an `@` element (Entry names 3 and 4).
fun slugOf[e: Entry]: lone Elem {
  { s: Elem | #e.name >= 2 and e.name[0] = s and s not in EStore + EAt }
}

// Problems, reading A: the paragraph under the table is an exception to
// both rows. "When one of the pair is an `@` entry, only the `@` entries
// of the pair are left out."
fun leftOutA[es: set Entry]: set Entry {
  { e: es | some f: es | clash[e, f] and (atEntry[e] or not atEntry[f]) }
}
// Problems, reading B: "Where an entry name fits both rows,
// `duplicate-entry` applies", and its Left out column, "The memo", takes
// the memo the twice-given name is under, `@` entries or not.
fun leftOutB[es: set Entry]: set Entry {
  leftOutA[es]
  + { g: es | some e, f: es | twice[e, f] and atEntry[e] and some slugOf[e] and slugOf[g] = slugOf[e] }
}

// KNOWN: `go/@a` given twice is a `duplicate-entry` (a name twice),
// whose Left out is "The memo", and a pair with `@` entries, of which
// "only the `@` entries of the pair are left out". Read one way the memo
// `go` survives, read the other it is left out.
assert atDuplicateReadingsAgree {
  all es: set Entry | leftOutA[es] = leftOutB[es]
}
check atDuplicateReadingsAgree for 4 but 3 seq
