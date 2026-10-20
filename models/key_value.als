/*
 * spec/encodings/txtar.md Syntaxes, Key-value: keys, the key escape,
 * comments and marker lines; the `terms` split of value and definition.
 *
 * Byte classes: a letter, `\`, `#`, `=`, `-`, and space (with tab).
 * Values here are inline: a value that is exactly `<<WORD` "can only be
 * written as a here-document", and here-documents are txtar.als's.
 */
// RENDER: K=k Bs=\\ Hash=# Eq== D=- Sp=␣
// HIDE: Ch K Bs Hash Eq D Sp
module key_value

abstract sig Ch {}
one sig K, Bs, Hash, Eq, D, Sp extends Ch {}

fun one_[c: Ch]: seq Ch { 0 -> c }

// Layout 1, as in txtar.als.
pred marker[s: seq Ch] {
  #s >= 7
  s[0] = D and s[1] = D and s[2] = Sp
  let n = #s | s[sub[n, 3]] = Sp and s[sub[n, 2]] = D and s[sub[n, 1]] = D
  some i: s.inds | i >= 3 and i <= sub[#s, 4] and s[i] != Sp
}
// Key-value 3 and 4: comments and blank lines are dropped.
pred comment[s: seq Ch] { s[0] = Hash }
pred blank[s: seq Ch] { s.elems in Sp }

// A key and a value, and the line an encoder writes for them: the key
// escaped with `\` when it starts with `\` or `#`, or when the line
// would otherwise be a marker line.
sig KV { key, value, line: seq Ch }
fact {
  all kv: KV {
    some kv.key and Eq not in kv.key.elems
    #kv.key <= 4 and #kv.value <= 4
    let plain = kv.key.append[one_[Eq]].append[kv.value] |
      (kv.key[0] in Bs + Hash or marker[plain])
        implies kv.line = one_[Bs].append[plain] else kv.line = plain
  }
}

// Key-value: "The first `=` ends the key ... A key written with `\` as
// its first byte has that byte removed".
pred parses[line, key, value: seq Ch] {
  let e = min[{ i: line.inds | line[i] = Eq }], raw = line.subseq[0, sub[e, 1]] {
    some e
    raw[0] = Bs implies key = raw.rest else key = raw
    value = line.subseq[add[e, 1], sub[#line, 1]]
  }
}

// Every key and value has a line, and the line reads back as them: not a
// marker line, not a comment, not blank.
assert keyValueRoundTrips {
  all kv: KV | not marker[kv.line] and not comment[kv.line] and not blank[kv.line]
    and parses[kv.line, kv.key, kv.value]
}
check keyValueRoundTrips for 3 but 10 seq, 5 int

// ---------------------------------------------------------------------
// `terms`: "The value ends at the first space or tab that isn't escaped,
// so a space in it is `\ `." A value as a filter writes it, escapes
// included, then optionally a space and a definition.

sig Term { tv: seq Ch, tesc: set Int, tdef: seq Ch, tline: seq Ch }
fact {
  all t: Term {
    some t.tv and #t.tv <= 4 and #t.tdef <= 3
    t.tesc in t.tv.inds
    all i: t.tv.inds | i in t.tesc iff (t.tv[i] = Bs and sub[i, 1] not in t.tesc)
    all i: t.tesc | add[i, 1] in t.tv.inds
    all i: t.tv.inds | t.tv[i] = Sp implies sub[i, 1] in t.tesc
    some t.tdef implies t.tline = t.tv.append[one_[Sp]].append[t.tdef] else t.tline = t.tv
  }
}
fun valueEnd[t: Term]: lone Int {
  min[{ k: t.tline.inds | t.tline[k] = Sp and sub[k, 1] not in t.tesc }]
}
// The value comes back whole: the split is where the writer put it.
assert termSplitIsExact {
  all t: Term | some t.tdef implies valueEnd[t] = #t.tv
}
check termSplitIsExact for 2 but 8 seq, 5 int
