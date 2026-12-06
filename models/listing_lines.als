/*
 * spec/memo.md Listings 4: how a listing line splits into its text,
 * its tags and its documentation.
 *
 * The text before the comment is a listing line as Listings 1 and 2
 * print it: every space (reserved, Filters) and every `#` (Listings 2)
 * in it is escaped. The documentation is `def`.
 */
// RENDER: L=a Sp=␣ Hash=# LBr=[ RBr=] Bs=\\ Eq==
// HIDE: Ch L Sp Hash LBr RBr Bs Eq
module listing_lines
open lines

abstract sig Ch {}
one sig L, Sp, Hash, LBr, RBr, Bs, Eq extends Ch {}

sig Line {
  text: seq Ch, esc: set Int,      // the listing text and its escapes
  tags: seq Ch, hasTags: lone Line,
  def: seq Ch,
  printed: seq Ch
}

fun sep: seq Ch { 0 -> Sp + 1 -> Hash + 2 -> Sp }
fun one_[c: Ch]: seq Ch { 0 -> c }

fact lines {
  all l: Line {
    some l.text
    // printed, a line is at most 4 + 3 + 4 + 1 + 4 = 16 long (text,
    // ` # `, `[tags]`, space, `\` and documentation), so the checks
    // run at 16 seq, and 6 int to hold the length 16
    #l.text <= 4 and #l.tags <= 2 and #l.def <= 3
    escapes[l.text, l.esc, Bs]
    all i: l.text.inds | l.text[i] = Sp implies sub[i, 1] in l.esc
    all i: l.text.inds | l.text[i] = Hash implies sub[i, 1] in l.esc
    // tags: KEY=VALUE separated by spaces, no brackets
    l.hasTags in l
    no l.hasTags implies no l.tags
    some l.hasTags implies (some l.tags and l.tags.elems in L + Eq + Sp)
    // Listings 4
    let tagPart = (some l.hasTags implies one_[LBr].append[l.tags].append[one_[RBr]] else none -> none),
        gap = (some l.hasTags and some l.def implies one_[Sp] else none -> none) |
      (some l.hasTags or some l.def) implies
        l.printed = l.text.append[sep].append[tagPart].append[gap].append[printedDef[l]]
      else l.printed = l.text
  }
}

// Listings 4, the `\` before documentation that starts with `[` or `\`
fun printedDef[l: Line]: seq Ch {
  some l.def and l.def[0] in LBr + Bs implies one_[Bs].append[l.def] else l.def
}

pred sepAt[p: seq Ch, k: Int] { p[k] = Sp and p[add[k, 1]] = Hash and p[add[k, 2]] = Sp }

// A reader that takes the comment to start at the first ` # `.
fun firstSep[l: Line]: lone Int { min[{ k: l.printed.inds | sepAt[l.printed, k] }] }
// A reader that skips a ` # ` whose space is escaped.
fun firstUnescapedSep[l: Line]: lone Int {
  min[{ k: l.printed.inds | sepAt[l.printed, k] and sub[k, 1] not in l.esc }]
}

// Listings 4: the comment starts where the text ends, for a reader that
// knows the escapes of the text
assert unescapedSeparatorEndsText {
  all l: Line | (some l.hasTags or some l.def) implies firstUnescapedSep[l] = #l.text
}
check unescapedSeparatorEndsText for 2 but 16 seq, 6 int

// Listings 2 and 4: the first ` # ` ends the text. Without the `#`
// escape, `a #` with documentation `x` would print as `a\ # # x`.
assert firstSeparatorEndsText {
  all l: Line | (some l.hasTags or some l.def) implies firstSep[l] = #l.text
}
check firstSeparatorEndsText for 2 but 16 seq, 6 int

// Listings 4: a comment that opens with `[...]` has tags. Without the
// `\` before documentation that starts with `[`, `topic # [draft] notes`
// would read as tags.
assert bracketMeansTags {
  all l: Line | (some l.hasTags or some l.def) implies
    let c = add[#l.text, 3] |
      ((l.printed[c] = LBr and some k: l.printed.inds | k > c and l.printed[k] = RBr) iff some l.hasTags)
}
check bracketMeansTags for 2 but 16 seq, 6 int

// Listings 4: without documentation, the line ends with the tags. Empty
// documentation starts with neither `[` nor `\`, so gets no `\`.
assert tagsEndLineWithoutDoc {
  all l: Line | (some l.hasTags and no l.def) implies l.printed.last = RBr
}
check tagsEndLineWithoutDoc for 2 but 16 seq, 6 int

// A reader that skips the tags (tags hold no `]`) and the space after
// them, and drops one leading `\` of the rest.
fun docStart[l: Line]: Int {
  let c = add[#l.text, 3] |
    l.printed[c] = LBr implies add[min[{ k: l.printed.inds | k > c and l.printed[k] = RBr }], 2] else c
}
fun readDoc[l: Line]: seq Ch {
  let d = l.printed.subseq[docStart[l], sub[#l.printed, 1]] | d[0] = Bs implies d.rest else d
}

// Listings 4: the reader gets the documentation back, also when it
// starts with `[` or `\`
assert documentationReadsBack {
  all l: Line | (some l.hasTags or some l.def) implies readDoc[l] = l.def
}
check documentationReadsBack for 2 but 16 seq, 6 int
