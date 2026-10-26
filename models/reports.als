/*
 * spec/memo.md Reports and Layout: report lines as printed, and how a
 * reader tells them from the rest of an answer.
 */
// RENDER: A=a Bs=\\ N=n LF=⏎
// HIDE: Ch A Bs N LF Kind Report Scope Block Listing Empty
module reports

// ---------------------------------------------------------------------
// Reports 4: "A line feed in the ATTRIBUTE or DETAIL of a report line
// is printed as `\n`, so every report line is one line." Nothing else
// is escaped. Bytes by class: a letter, `\`, `n`, and the line feed.

abstract sig Ch {}
one sig A, Bs, N, LF extends Ch {}

sig Detail { text: seq Ch }

// `out` is `src` as printed.
pred printed[src, out: seq Ch] {
  #out = add[#src, #{ i: src.inds | src[i] = LF }]
  all j: src.inds | let q = add[j, #{ i: src.inds | src[i] = LF and i < j }] {
    src[j] = LF implies (out[q] = Bs and out[add[q, 1]] = N) else out[q] = src[j]
  }
}

// Reports 3: "The answer to a call has a report line, `BROKEN: PROBLEM:
// DETAIL`, for every problem ... present in the call". Reports 4:
// "`BROKEN:` lines are compared as printed, without the line feed that
// ends them. Identical `BROKEN:` lines are printed once." Problems here
// share their name and differ by detail, so two of them share one line
// when their details print alike.
sig Problem { detail: one Detail }
pred printAlike[p, q: Problem] {
  some o: Detail | printed[p.detail.text, o.text] and printed[q.detail.text, o.text]
}
pred oneLine[p, q: Problem] { printAlike[p, q] }

// Two problems with different details keep a report line each.
// KNOWN: Reports 4 dedupes identical printed lines:
// a detail with a line feed and one with
// a literal `\n` print alike, and the answer has one line for both.
assert noReportLost {
  all p, q: Problem | oneLine[p, q] implies p.detail.text = q.detail.text
}
check noReportLost for 3 but 4 seq expect 1

// Every printed report line is one line.
assert printedHasNoLineFeed {
  all d, p: Detail | printed[d.text, p.text] implies LF not in p.text.elems
}
check printedHasNoLineFeed for 3 but 4 seq

// ---------------------------------------------------------------------
// Telling report lines apart. Reports 4: "Report lines are always
// printed first, before any scope line ... An answer with no report
// lines starts with the line `OK` instead. One empty line follows the
// report lines, or `OK`, when blocks or listing lines follow." So a
// line starting `MALFORMED: ` or `BROKEN: ` after that empty line is
// part of an instruction or a listing line, and a `list` answer prints
// its report lines first too.
//
// An answer is a sequence of lines of a kind. `marked` lines start with
// `MALFORMED: ` or `BROKEN: `: every report line, and any other line
// whose text happens to. A listing line can: the attribute name
// `MALFORMED:` is valid (`:` is a `namechar`), and with a comment its
// line is `MALFORMED: # ...` (Listings 4).

abstract sig Kind {}
one sig Report, Ok, Scope, Block, Listing, Empty extends Kind {}

sig Answer { lines: seq Kind, marked: set Int, isList: lone Answer }
fun header: set Kind { Report + Ok }
fact answers {
  all a: Answer {
    a.isList in a
    a.marked in a.lines.inds
    all i: a.lines.inds | a.lines[i] = Report implies i in a.marked
    a.lines.elems in (some a.isList implies header + Listing + Empty else header + Scope + Block + Empty)
    // report lines first, or `OK` alone first (Reports 4, Layout 1)
    some a.lines and a.lines[0] in header
    all i: a.lines.inds | a.lines[i] = Ok implies i = 0
    all i, j: a.lines.inds | i < j and a.lines[j] = Report implies a.lines[i] = Report
    // one empty line after the header when anything follows it
    all i: a.lines.inds | (a.lines[i] in header and some a.lines[add[i, 1]] and a.lines[add[i, 1]] not in header)
      implies a.lines[add[i, 1]] = Empty
    // get answers: a scope line right after that empty line and before
    // every first block (Layout 3); empty lines otherwise only between
    // blocks (Layout 1)
    no a.isList implies (all i: a.lines.inds | a.lines[i] = Block and
      (no j: a.lines.inds | j < i and a.lines[j] = Block) implies a.lines[sub[i, 1]] = Scope)
    no a.isList implies (all i: a.lines.inds | a.lines[i] = Empty implies
      (a.lines[sub[i, 1]] in header and a.lines[add[i, 1]] = Scope)
      or (a.lines[sub[i, 1]] = Block and a.lines[add[i, 1]] in Block + Scope))
    // list answers: the one empty line is the one after the header
    some a.isList implies (all i: a.lines.inds | a.lines[i] = Empty implies
      (a.lines[sub[i, 1]] in header and a.lines[add[i, 1]] = Listing))
    // a scope line, `OK` and an empty line are never marked
    all i: a.marked | a.lines[i] not in Scope + Ok + Empty
  }
}

// How a reader classifies a line: a marked line before the first empty
// line is a report line.
pred readAsReport[a: Answer, i: Int] {
  i in a.marked and no j: a.lines.inds | a.lines[j] = Empty and j < i
}

// A reader classifies every line correctly, in `get` and `list`
// answers. Without `OK` and the empty line in `list` answers, a listing
// line for the attribute name `MALFORMED:` would read as a report line.
assert reportLinesAreRecognised {
  all a: Answer, i: a.lines.inds | readAsReport[a, i] iff a.lines[i] = Report
}
check reportLinesAreRecognised for 3 but 5 seq

// The check isn't vacuous: there are `list` answers with `OK` and a
// listing line starting `MALFORMED: `, and `get` answers with report
// lines and a block line starting `MALFORMED: `.
run listWithMarkedListing {
  some a: Answer | some a.isList and a.lines[0] = Ok and some i: a.marked | a.lines[i] = Listing
} for 3 but 5 seq
run getWithMarkedBlock {
  some a: Answer | no a.isList and Report in a.lines.elems
    and some i: a.marked | a.lines[i] = Block
} for 3 but 5 seq
