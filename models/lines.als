/*
 * Line and escape rules more than one model uses. Each model has its
 * own byte classes, so these take the classes they need as arguments.
 */
module lines

// encodings/txtar.md Layout 1: "A marker line starts with `-- `, ends
// with ` --`, and has text between the two. That text, with leading
// and trailing white space ... removed, is the entry's name. If nothing
// remains, the line is not a marker line." `sp` is space (0x20),
// `white` every class of White_Space bytes, `sp` included.
pred marker[s: seq univ, dash, sp: univ, white: set univ] {
  #s >= 7
  s[0] = dash and s[1] = dash and s[2] = sp
  let n = #s | s[sub[n, 3]] = sp and s[sub[n, 2]] = dash and s[sub[n, 1]] = dash
  some i: s.inds | i >= 3 and i <= sub[#s, 4] and s[i] not in white
}

// query-language.md Grammar: "a backslash makes the next byte literal".
// `esc` holds the index of every `\` (`bs`) that starts an escape.
pred escapes[s: seq univ, esc: set Int, bs: univ] {
  esc in s.inds
  all i: s.inds | i in esc iff (s[i] = bs and sub[i, 1] not in esc)
  // an escape needs a byte after it
  all i: esc | add[i, 1] in s.inds
}
