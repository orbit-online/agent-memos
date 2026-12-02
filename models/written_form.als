/*
 * The written form of attributes: what a listing prints, and what a
 * lookup and a call carry (Notifications, `written`).
 *
 * spec/memo.md Filters, Notifications, Lookups;
 * spec/memo.md Listings 1 and 2.
 *
 * Bytes are modelled by class. Each class stands for the bytes that
 * every grammar rule here treats alike:
 *
 *   BP      letters, digits and the rest that no rule reserves
 *   BColon  `:`
 *   BHash   `#`
 *   BBq     the backtick, 0x60
 *   BBs     `\`
 *   BSp     space (and tab)
 *   BEq     `=` (and `<`, `>`)
 *   BBang   `!`
 *   BStar   `*` (and `?`)
 *   BBrace  `{` (and `}`, `,`, `[`, `]`)
 *
 * Line feeds are left out: no filter value and no lookup can hold one.
 */
// HIDE: Byte BP BColon BHash BBq BBs BSp BEq BBang BStar BBrace
// RENDER: BP=a BColon=: BHash=# BBq=` BBs=\\ BSp=␣ BEq== BBang=! BStar=* BBrace={
module written_form
open lines

abstract sig Byte {}
one sig BP, BColon, BHash, BBq, BBs, BSp, BEq, BBang, BStar, BBrace extends Byte {}

// query-language Filters, `namechar`: any byte but HTAB LF SP ! * , < =
// > ? [ \ ] ` { }.
fun namechar: set Byte { BP + BColon + BHash }
// Filters, `char`: any byte but HTAB LF SP * , ? [ \ ] { }
fun char: set Byte { BP + BColon + BHash + BBq + BEq + BBang }
// Filters: "The reserved bytes are line feed, `[`, `]` and the bytes
// the notation uses": space and tab, line feed, = ! < >, \ , { } * ?,
// [ ].
fun reserved: set Byte { BSp + BEq + BBang + BBs + BStar + BBrace }
// Notifications, `wfirst`: `namechar` or an escape. `wchar`: any byte
// but HTAB LF SP * , ? [ \ ] ` { }.
fun wchar: set Byte { BP + BColon + BHash + BEq + BBang }

// An attribute name as a filter writes it (Filters, `name`).
sig AttrName { nb: seq Byte }
fact { all n: AttrName | some n.nb and n.nb.elems in namechar }

// A value as read (Filters: "Reading a value consumes its escapes and
// set syntax ... Each remaining byte is literal or special: an
// unescaped byte with a meaning in values is special, and every other
// byte is literal."). A value here is no set, so only `*` and `?` can
// be special. `special` holds the indices of the bytes special to a
// glob.
sig Read { rb: seq Byte, special: set Int }
fact {
  all r: Read {
    some r.rb
    r.special in r.rb.inds
    all i: r.special | r.rb[i] = BStar
  }
}

// Text written with escapes. `esc` holds the index of every `\` that
// starts an escape: in a value, "a backslash makes the next byte
// literal" (Filters).
sig Text { tb: seq Byte, esc: set Int }
fun escaped[t: Text]: set Int { { j: t.tb.inds | sub[j, 1] in t.esc } }
fun plain[t: Text]: set Int { t.tb.inds - t.esc - escaped[t] }
fact tokenize { all t: Text | some t.tb and escapes[t.tb, t.esc, BBs] }

// Reading `t` gives `r`.
pred reads[t: Text, r: Read] {
  #r.rb = sub[#t.tb, #t.esc]
  all j: t.tb.inds - t.esc |
    let k = sub[j, #{ e: t.esc | e < j }] {
      r.rb[k] = t.tb[j]
      k in r.special iff (j in plain[t] and t.tb[j] = BStar)
    }
}

// output Listings 2, for a value: "VALUE is the value as read. Every
// reserved byte (Filters) in it that is literal is escaped, at any
// position. A backtick is escaped too (Lookups 1), and so is `#` (4). Nothing else is escaped." So a glob's
// literal `*` and `?` are escaped and its special ones aren't.
pred listed[t: Text, r: Read] {
  reads[t, r]
  all j: escaped[t] | t.tb[j] in reserved + BBq + BHash
  all j: plain[t] | t.tb[j] not in reserved + BBq + BHash or t.tb[j] = BStar
}

// Notifications, `wattr`'s value: wfirst *( wchar / escape ).
pred writtenValue[t: Text] {
  0 in t.esc or t.tb[0] in namechar
  all j: plain[t] - 0 | t.tb[j] in wchar
}

pred nonGlob[r: Read] { no r.special }

// ---------------------------------------------------------------------

// output Listings 1 and 2, query-language Lookups 3: a listed attribute
// name fits a lookup and a call. Holds by construction: `namechar` has
// no backtick, and `name` is the only rule.
assert listedNameFitsLookup {
  all n: AttrName | n.nb.elems in namechar
}
check listedNameFitsLookup for 4 but 4 seq

// Listings 2 prints one text per value: the listing is a function of the
// value as read.
assert listingIsUnique {
  all t1, t2: Text, r: Read | listed[t1, r] and listed[t2, r] implies t1.tb = t2.tb
}
check listingIsUnique for 4 but 4 seq

// Filters: "Notation is never ambiguous". A text reads one way only.
assert readingIsUnique {
  all t: Text, r1, r2: Read | reads[t, r1] and reads[t, r2] implies (r1.rb = r2.rb and r1.special = r2.special)
}
check readingIsUnique for 4 but 4 seq

// Reading instruction 10: a line not marked `matching=glob`, "without
// its comment, can be copied unchanged into a lookup", and so into a
// call. A listed value that isn't a glob is a written value, and
// reading it gives back the value listed, whatever its first byte.
assert verbatimIntoCall {
  all t: Text, r: Read | listed[t, r] and nonGlob[r] implies (writtenValue[t] and reads[t, r])
}
check verbatimIntoCall for 4 but 4 seq

// A listed value with an escaped `#` and one starting with an escaped
// operator byte exist and copy into a call.
run listedEscapesCopy {
  some t: Text, r: Read | listed[t, r] and nonGlob[r] and writtenValue[t]
    and 0 in t.esc and t.tb[1] = BEq and BHash in t.tb.elems
} for 4 but 4 seq
