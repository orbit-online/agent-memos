/*
 * The written forms of attributes: what a listing prints, what a lookup
 * accepts, and what a notification holds.
 *
 * spec/query-language.md Grammar, Notifications, Lookups;
 * spec/output.md Listings 1 and 2.
 *
 * Bytes are modelled by class. Each class stands for the bytes that
 * every grammar rule here treats alike:
 *
 *   BP      letters, digits and the rest that no rule reserves
 *   BColon  `:`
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
// HIDE: Byte BP BColon BBq BBs BSp BEq BBang BStar BBrace
// RENDER: BP=a BColon=: BBq=` BBs=\\ BSp=␣ BEq== BBang=! BStar=* BBrace={
module written_form

abstract sig Byte {}
one sig BP, BColon, BBq, BBs, BSp, BEq, BBang, BStar, BBrace extends Byte {}

// query-language Grammar, `namechar`: any byte but HTAB LF SP ! * , < =
// > ? [ \ ] { }. The range %x5E-7A includes the backtick.
fun namechar: set Byte { BP + BColon + BBq }
// Grammar, `char`: any byte but HTAB LF SP * , ? [ \ ] { }
fun char: set Byte { BP + BColon + BBq + BEq + BBang }
// Grammar: "Only the bytes the notation uses, and `[` and `]`, are
// reserved": space and tab, line feed, = ! < >, \ , { } * ?, [ ].
fun reserved: set Byte { BSp + BEq + BBang + BBs + BStar + BBrace }
// Lookups, `rnamechar`: any byte but HTAB LF SP ! * , < = > ? [ \ ] ` { }
fun rnamechar: set Byte { BP + BColon }
// Lookups, `rchar`: any byte but HTAB LF SP * , ? [ \ ] ` { }
fun rchar: set Byte { BP + BColon + BEq + BBang }
// Notifications, `lead`: not "!", "<", "=" or ">"
fun lead: set Byte { Byte - BEq - BBang }

// An attribute name as a filter writes it (Grammar, `name`).
sig AttrName { nb: seq Byte }
fact { all n: AttrName | some n.nb and n.nb.elems in namechar }

// A value as read (Grammar: "Reading a value removes its escapes and
// leaves its bytes, each either literal or, for an unescaped `*` or
// `?`, special to a glob"). `special` holds the indices of the bytes
// special to a glob.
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
// literal" (Grammar).
sig Text { tb: seq Byte, esc: set Int }
fun escaped[t: Text]: set Int { { j: t.tb.inds | sub[j, 1] in t.esc } }
fun plain[t: Text]: set Int { t.tb.inds - t.esc - escaped[t] }
fact tokenize {
  all t: Text {
    some t.tb
    t.esc in t.tb.inds
    all i: t.tb.inds |
      i in t.esc iff (t.tb[i] = BBs and sub[i, 1] not in t.esc)
    // an escape needs a byte after it
    all i: t.esc | add[i, 1] in t.tb.inds
  }
}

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
// reserved byte (query language, Grammar) in it that stands for itself
// is escaped, at any position, so a glob's literal `*` and `?` are
// escaped and its special ones aren't. A backtick is escaped too (query
// language, Lookups 1). Nothing else is escaped."
pred listed[t: Text, r: Read] {
  reads[t, r]
  all j: escaped[t] | t.tb[j] in reserved + BBq
  all j: plain[t] | t.tb[j] not in reserved + BBq or t.tb[j] = BStar
}

// Lookups, `wattr`'s value: rfirst *( rchar / escape ).
pred lookupValue[t: Text] {
  0 in t.esc or t.tb[0] in rnamechar
  all j: plain[t] - 0 | t.tb[j] in rchar
}
// Lookups, `rname`.
pred lookupName[n: AttrName] { n.nb.elems in rnamechar }

// Notifications: `attribute = name "=" lead *OCTET`. A value read from a
// lookup has no special bytes: Lookups 2 allows no globs.
pred wellFormedAttribute[n: AttrName, r: Read] {
  n.nb.elems in namechar
  r.rb[0] in lead
}

pred nonGlob[r: Read] { no r.special }

// ---------------------------------------------------------------------

// output Listings 2: "A line that isn't a glob can therefore be copied
// into a lookup." Listings 1 prints attribute names the same way, and
// Lookups 3 lists "the attribute names a caller passes".
// KNOWN: an attribute name with a backtick is valid in a filter and in
// a notification (`namechar` has 0x60) but not in a lookup (`rnamechar`
// leaves it out), and names have no escapes.
assert listedNameFitsLookup {
  all n: AttrName | lookupName[n]
}
check listedNameFitsLookup for 4 but 4 seq

// output Listings 2, the value: a listed value that isn't a glob fits
// the lookup grammar.
assert listedValueFitsLookup {
  all t: Text, r: Read | listed[t, r] and nonGlob[r] implies lookupValue[t]
}
check listedValueFitsLookup for 4 but 4 seq

// output Listings 2 with query-language Lookups 2: "Removing the
// escapes from each constraint gives an attribute of the notification.
// Notifications applies to each of these attributes." Copied into a
// lookup, a listed line gives back the attribute that was listed, and
// it is well formed.
// KNOWN: a filter may write a value that starts with an operator byte by
// escaping it (Grammar: `a<\=b`), Listings 2 prints it escaped, and the
// lookup's reading gives a value starting with `=` or `!`, which
// Notifications `lead` makes malformed. The
// listing line can't be used.
assert listedValueGivesAttribute {
  all n: AttrName, t: Text, r: Read |
    listed[t, r] and nonGlob[r] and lookupName[n] implies wellFormedAttribute[n, r]
}
check listedValueGivesAttribute for 4 but 4 seq

// Listings 2 prints one text per value: the listing is a function of the
// value as read.
assert listingIsUnique {
  all t1, t2: Text, r: Read | listed[t1, r] and listed[t2, r] implies t1.tb = t2.tb
}
check listingIsUnique for 4 but 4 seq

// Grammar: "Notation is never ambiguous". A text reads one way only.
assert readingIsUnique {
  all t: Text, r1, r2: Read | reads[t, r1] and reads[t, r2] implies (r1.rb = r2.rb and r1.special = r2.special)
}
check readingIsUnique for 4 but 4 seq

// Not a claim of the spec: a line copied verbatim from a listing
// or an instruction should work in a call. A call carries
// a notification's attributes, which have no escapes (Notifications 1),
// so a listed line copied verbatim into a call should be the attribute.
// KNOWN: every escaped byte breaks it: `topic=release\ notes` passed as
// is gives a value with a backslash in it, which matches nothing and is
// not reported.
assert verbatimIntoCall {
  all t: Text, r: Read | listed[t, r] and nonGlob[r] implies t.tb = r.rb
}
check verbatimIntoCall for 4 but 4 seq
