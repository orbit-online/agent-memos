/*
 * spec/output.md Listings 4: how a listing line splits into its text,
 * its tags and its definition.
 *
 * "A comment starts with exactly ` # ` after the line ... When the line
 * has tags, the comment then has `[KEY=VALUE ...]`, the tags separated
 * by spaces. A space follows the brackets when a definition follows.
 * The rest of the comment is a definition."
 *
 * The text before the comment is a listing line as Listings 1 and 2
 * print it: every space in it is escaped (`\ `), since space is reserved
 * (query language, Grammar). Definitions are prose: any bytes but line
 * feeds (store model, Definitions 2).
 */
// RENDER: L=a Sp=␣ Hash=# LBr=[ RBr=] Bs=\\ Eq==
// HIDE: Ch L Sp Hash LBr RBr Bs Eq
module listing_lines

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
    // lengths that fit the sequence bound (12) once printed
    #l.text <= 4 and #l.tags <= 2 and #l.def <= 3
    // escapes in the text, as in written_form.als
    l.esc in l.text.inds
    all i: l.text.inds | i in l.esc iff (l.text[i] = Bs and sub[i, 1] not in l.esc)
    all i: l.esc | add[i, 1] in l.text.inds
    // every space in the text is escaped
    all i: l.text.inds | l.text[i] = Sp implies sub[i, 1] in l.esc
    // tags: KEY=VALUE separated by spaces, no brackets
    l.hasTags in l
    no l.hasTags implies no l.tags
    some l.hasTags implies (some l.tags and l.tags.elems in L + Eq + Sp)
    // definitions hold no line feed (not modelled)
    // Listings 4: the printed line
    let tagPart = (some l.hasTags implies one_[LBr].append[l.tags].append[one_[RBr]] else none -> none),
        gap = (some l.hasTags and some l.def implies one_[Sp] else none -> none) |
      (some l.hasTags or some l.def) implies
        l.printed = l.text.append[sep].append[tagPart].append[gap].append[l.def]
      else l.printed = l.text
  }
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
check unescapedSeparatorEndsText for 2 but 12 seq, 5 int

// "A comment starts with exactly ` # ` after the line": the first ` # `
// is where the text ends.
// KNOWN: a value ending in an escaped space and `#` (the value `a #`,
// printed `a\ #`) puts a ` # ` across the end of the text: `a\ # # x`.
// The spec doesn't say the separator's space is unescaped, so a reader
// that takes the first ` # ` cuts the text short.
assert firstSeparatorEndsText {
  all l: Line | (some l.hasTags or some l.def) implies firstSep[l] = #l.text
}
check firstSeparatorEndsText for 2 but 12 seq, 5 int

// A comment that starts with `[` and closes it with `]` has tags.
// KNOWN: a definition that starts with a bracketed word, on a line
// without tags (`topic # [draft] notes`), reads as tags followed by a
// definition. Nothing in Listings 4 or the Reading instruction tells the
// two apart.
assert bracketMeansTags {
  all l: Line | (some l.hasTags or some l.def) implies
    let c = add[#l.text, 3] |
      ((l.printed[c] = LBr and some k: l.printed.inds | k > c and l.printed[k] = RBr) iff some l.hasTags)
}
check bracketMeansTags for 2 but 12 seq, 5 int
