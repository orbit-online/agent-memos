/*
 * spec/memo.md Listings 4: how a listing line splits into its text,
 * its tags and its documentation.
 *
 * "A comment starts with exactly ` # ` after the line, with no
 * alignment across lines. It may open with **tags**: `KEY=VALUE` pairs
 * in brackets, separated by spaces (`[KEY=VALUE ...]`). ... A space
 * follows the brackets when documentation follows. The rest of the
 * comment is documentation."
 *
 * The text before the comment is a listing line as Listings 1 and 2
 * print it: every space in it is escaped (`\ `), since space is reserved
 * (query language, Filters), and so is every `#` (Listings 2).
 * Documentation is prose: any bytes but line feeds and carriage returns
 * (store model, Documentation 1). The model calls it `def`.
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
    // lengths that fit the sequence bound (13) once printed
    #l.text <= 4 and #l.tags <= 2 and #l.def <= 3
    escapes[l.text, l.esc, Bs]
    // every space in the text is escaped
    all i: l.text.inds | l.text[i] = Sp implies sub[i, 1] in l.esc
    // Listings 2: every `#` in the text is escaped too
    all i: l.text.inds | l.text[i] = Hash implies sub[i, 1] in l.esc
    // tags: KEY=VALUE separated by spaces, no brackets
    l.hasTags in l
    no l.hasTags implies no l.tags
    some l.hasTags implies (some l.tags and l.tags.elems in L + Eq + Sp)
    // documentation holds no line feed (not modelled)
    // Listings 4: the printed line
    let tagPart = (some l.hasTags implies one_[LBr].append[l.tags].append[one_[RBr]] else none -> none),
        gap = (some l.hasTags and some l.def implies one_[Sp] else none -> none) |
      (some l.hasTags or some l.def) implies
        l.printed = l.text.append[sep].append[tagPart].append[gap].append[printedDef[l]]
      else l.printed = l.text
  }
}

// Listings 4: "Documentation that starts with `[` or `\` is printed with
// a `\` before it." This models only the `[` case.
fun printedDef[l: Line]: seq Ch {
  l.def[0] = LBr implies one_[Bs].append[l.def] else l.def
}

pred sepAt[p: seq Ch, k: Int] { p[k] = Sp and p[add[k, 1]] = Hash and p[add[k, 2]] = Sp }

// A reader that takes the comment to start at the first ` # `.
fun firstSep[l: Line]: lone Int { min[{ k: l.printed.inds | sepAt[l.printed, k] }] }
// A reader that skips a ` # ` whose space is escaped.
fun firstUnescapedSep[l: Line]: lone Int {
  min[{ k: l.printed.inds | sepAt[l.printed, k] and sub[k, 1] not in l.esc }]
}

// Where the comment starts is where the text ends, for a reader that
// knows the text's escapes: holds.
assert unescapedSeparatorEndsText {
  all l: Line | (some l.hasTags or some l.def) implies firstUnescapedSep[l] = #l.text
}
check unescapedSeparatorEndsText for 2 but 13 seq, 5 int

// "A comment starts with exactly ` # ` after the line": the first ` # `
// is where the text ends, for a reader that knows nothing of escapes. Without Listings 2's `#`
// escape, the value `a #` printed `a\ #` put a ` # ` across the end of
// the text: `a\ # # x`.
assert firstSeparatorEndsText {
  all l: Line | (some l.hasTags or some l.def) implies firstSep[l] = #l.text
}
check firstSeparatorEndsText for 2 but 13 seq, 5 int

// A comment that starts with `[` and closes it with `]` has tags. Without
// Listings 4's `\` before documentation that starts with `[`, a line
// without tags whose documentation starts with a bracketed word (`topic #
// [draft] notes`) would read as tags followed by documentation.
assert bracketMeansTags {
  all l: Line | (some l.hasTags or some l.def) implies
    let c = add[#l.text, 3] |
      ((l.printed[c] = LBr and some k: l.printed.inds | k > c and l.printed[k] = RBr) iff some l.hasTags)
}
check bracketMeansTags for 2 but 13 seq, 5 int
