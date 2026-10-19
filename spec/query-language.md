# memo query language

Version: query 1.0. Status: draft. This spec is normative: an implementation that disagrees
with it is wrong. Sections marked **Open** have no agreed text yet.

## Model

memo matches memos to a session the way content-based filtering does:
each memo carries a standing *filter*, and a description of the session is
matched against every *filter*.[^siena] Most of the terms defined below
come from Siena; *lookup* and *alternatives* don't. *Facet* and *focus*
come from
[faceted classification](https://en.wikipedia.org/wiki/Faceted_classification),[^ranganathan]
which also gives the discipline for choosing *facets*: each *facet* is one
aspect of what an instruction is about, orthogonal to the others.

The terms defined here are everyday words with a narrower meaning in this
spec. They are set in bold where they are defined and in italics wherever
they carry that meaning.

- **Attribute**: a *name* and a value, written `NAME=VALUE`.
- **Name**: what an *attribute* is called (`topic`, `date`). A
  *notification* may have several *attributes* of one *name*. The *name* of
  a *classification* *attribute* is a *facet*.
- **Notification**: the description of the session a memo call passes, a
  set of *attributes*. A *notification* is data: every value in it is
  concrete. The query is in the *filters*.
- **Filter**: a set of *constraints*. A memo has zero or more *filters*.
- **Constraint**: a *name*, an operator and a value (`topic=memos`,
  `topic!=finance`, `date>=2026-10-01`).
- **Covers**: a *filter* *covers* a *notification* when the *notification*
  meets it: the memo applies to the session described (see Matching).
- **Overlaps**: a *filter* *overlaps* a *notification* when it *covers* some
  *completion* of it: the memo could apply to a session that agrees with
  the *notification* on every *name* the *notification* has (see
  Overlaps).
- **Lookup**: how an instruction asks for memos, or for the *names*
  and values to find them with (see Lookups).
- **Alternatives**: things of which one is enough: the values of a *set
  constraint*, a memo's *filters*, and a *notification*'s *attributes* of
  one *name* (see Matching).

*Attributes* come in two kinds. Matching treats them alike; they differ in
what they say.

- **Classification**: what an instruction is about. The *name* of a
  *classification* *attribute* is a **facet**, its value a **term**, the
  *attribute* a **focus** (plural **foci**): `topic=memos`,
  `activity=coding`, `command=plan`, `repo=orbit-online/agent-memos`. *Facets*
  are open: a store may introduce one without a registry, so they are not
  collectively exhaustive. `topic` is a *facet* like any other; memo has
  no topic-based subscription in the publish/subscribe sense.
- **Situation**: where and when an instruction is delivered, independent
  of what it is about:[^dey] `arch`, `machine`, `environment`,
  `capability.*`, `session-phase`, `path`, `hook`, `date`, `time`. `path`
  is a *situation*: an instruction for `path=/tmp` holds for whatever work
  happens there. `repo` is a *classification*: an instruction for a repo
  follows the repo wherever it is checked out.

The line between the two isn't sharp: a path can be what an instruction
is about as much as where it is delivered. Nothing in the query language
depends on it. *Facet*, *focus* and *term* are the words for talking
about what instructions are classified by; *name*, *attribute* and value
are the words for the notation, and apply to every *attribute*.

*Attributes* also differ in who supplies them:

- **Explicit**: passed by whoever calls memo (`topic=memos`,
  `hook=startup`, `path=~/src/app`).
- **Injected**: added to the *notification* by memo itself, without the
  caller naming them: values memo can determine on its own, such as
  `date` and `time`, and values describing the environment it runs in.
  Siena does the same with the timestamp it adds to every
  notification.[^siena]

An *explicit* *attribute* replaces the *injected* ones of its *name* (see
Notifications). How memo obtains *injected* values is not part of the
query language.

The two distinctions are independent: a source may inject a
*classification* *attribute* it can determine, such as the repo checked
out at the session's path, and a caller may pass a *situation* one, such
as `path` or `hook`.

Call parameters (which stores to search, how to order the results) and
memo metadata (whether a memo is enabled) are not part of the query
language.

## Requirements

Why the language is shaped the way it is. Each requirement names the
rules that meet it.

1. **Portability.** Instructions written for one implementation work in
   another, whatever file format it stores them in. (Lookups, Versions.)
2. **Locality.** A memo states only the conditions it cares about; every
   other *attribute* of the session is irrelevant to it. (Matching 2:
   *attributes* a *filter* doesn't constrain are ignored.)
3. **Open vocabulary.** Anyone can add a *facet* or an *injected*
   *attribute* without a registry, and a new *attribute* never stops memos
   written before it existed from matching. (Model; Matching 2.)
4. **Gating on demand.** A memo about a *facet* applies only when the
   session names that *facet*; otherwise every memo about some topic would
   apply in every session. A *constraint* on a *name* the *notification*
   has no *attribute* of is never met, `!=` included. (Matching 4.)
5. **No combinatorial writing.** Neither a memo nor a call spells out
   combinations: *alternatives* within a *name* go in a *set constraint*,
   *alternatives* across *names* in separate *filters*, and a *notification*
   lists each *focus* once. (Matching 1, 3 and 4.)
6. **Monotonicity.** Adding an *attribute* to a *notification* never stops
   a memo from *covering* it, so the outcome stays predictable as a
   session's description grows. (Matching 3 and 4. No operator tests for
   the absence of a value; the members a set-valued property lacks are
   injected as `false`, Matching 6.) An *explicit* *attribute*
   replacing an *injected* one is a replacement, not an addition.
   *Overlaps* is not monotone: more *attributes* leave fewer *completions*,
   which is the point.
7. **Union.** A memo *covers* a *notification* exactly when it *covers*
   one of its *single-valued notifications*, so results for each *focus*
   can be computed on their own and combined. (Matching 3.)
8. **Could apply as well as applies.** Besides whether a memo applies to a
   session, the language answers whether it could apply to a session like
   it. (Overlaps.)
9. **No surprises.** Someone who knows shell globs, gitignore and RFC 3339
   can read and write *filters* without this spec: borrowed standards are
   used as written, notation is never ambiguous, there is no quoting, and
   a *notification* holds only concrete data. (Grammar, Notifications,
   Types, Globs, Lookups.)
10. **Versions.** Every *filter*, *notification* and *lookup* is read
   at a known version, so a change to the language has a source and a
   target version and migrating to it is a job for tooling. (Versions.)

## Versions

Versions are numbered as [versions.md](versions.md) says. One version
covers everything this spec defines: *filters*, *notifications* and
*lookups*. A store's query language version follows from its memo
version (versions.md, Memo versions).

1. The same meaning across minor versions is:
   - for a *filter*, *covering* and *overlapping* the same *notifications*;
   - for a *notification*, the same *attributes*, with the same ones
     malformed;
   - for a *lookup*, the same answer over the same stores.

   A newly reserved byte needs a new major version, since values that
   use it unescaped would change meaning.
2. A *lookup* in a memo's instructions is written in the query language
   version its store states, so migrating a store migrates its
   *lookups* too.
3. A *notification* states no version; it is read at the
   implementation's own.
4. The *lookups* in a store's instructions are read at the
   implementation's version too. An implementation that doesn't support
   their major version rejects the store. For a newer minor version,
   versions.md, Reading a store 2 applies: what the implementation can't
   read is a problem, and left out. How it reads older *lookups*
   (rewriting them, supporting a single major version) is up to it.

## Grammar

In [ABNF](https://www.rfc-editor.org/rfc/rfc5234). Its terminal values
are bytes, the encoding RFC 5234 section 2.4 leaves to the
specification using it, and `%s"..."` strings are case-sensitive
([RFC 7405](https://www.rfc-editor.org/rfc/rfc7405)):

```abnf
filter     = constraint *( 1*WSP constraint )
constraint = name operator value
name       = 1*namechar
namechar   = %x00-08 / %x0B-1F / %x22 / %x24-29 / %x2B / %x2D-3B
           / %x40-5A / %x5E-7A / %x7C / %x7E-FF
           ; any byte but HTAB LF SP ! # * , < = > ? [ \ ] { }
operator   = "!=" / "<=" / ">=" / "=" / "<" / ">"
value      = set / ( first *( char / escape / glob ) )
first      = namechar / "#" / escape / glob
set        = "{" [ item *( "," item ) ] "}"
item       = 1*( char / escape / glob )
char       = %x00-08 / %x0B-1F / %x21-29 / %x2B / %x2D-3E / %x40-5A
           / %x5E-7A / %x7C / %x7E-FF
           ; any byte but HTAB LF SP * , ? [ \ ] { }
escape     = "\" ( %x00-09 / %x0B-FF )
glob       = "*" / "?" / bracket
bracket    = "[" [ "!" ] bfirst *( char / escape / class ) "]"
bfirst     = %x00-08 / %x0B-1F / %x22-29 / %x2B / %x2D-3E / %x40-5A
           / %x5E-7A / %x7C / %x7E-FF / escape / class
           ; char but "!"
class      = "[:" 1*%x61-7A ":]"
```

- Notation is never ambiguous: a byte with a meaning is always escaped
  where it stands for itself, wherever it appears. New operators and
  special bytes follow the same rule.
- Only the bytes the notation uses are reserved: space and tab separate
  *constraints*, a line feed ends a *filter*, `=`, `!`, `<` and `>` form
  operators, `\`, `,`, `{`, `}`, `*`, `?`, `[` and `]` have a meaning
  in values, and `#` is kept out of *names*. Every other byte, control
  characters included, stands for itself.
- A *filter* is one line, so a line feed never appears in one.
- A *name* has no escapes, so it contains none of the reserved bytes.
  It also contains no `#` (0x23), which stores and listings use for
  comments; a value may. A *name* starting with `@` belongs to an
  extension (Extensions).
- The operator is the whole run of `!`, `=`, `<` and `>` bytes after the
  *name*, and must be one of the six: `a<>b` is an error (unknown
  operator `<>`). A value that starts with one of those bytes
  escapes it (`a<\=b`); after its first byte a value may contain them.
- In a value, a backslash makes the next byte literal, whatever it is
  except a line feed. There is no quoting.
- Braces only ever form a set, and only as the whole value; a brace
  anywhere else must be escaped. A set may have any number of members:
  `{a}` means `a`, and `{}` can't be met.
- Unescaped `*` and `?`, and a bracket expression in `[` and `]`, form a
  glob (Globs). A bracket expression holds bytes, ranges and character
  classes (`[:alpha:]`), and a `!` right after its `[` negates it. A
  reserved byte in it that stands for itself is escaped, as anywhere in
  a value, and so is a `!` right after the `[`. An unescaped glob
  byte where globs aren't allowed (Globs) is an error.
- How a memo's *filters* are stored is not part of the query language.
- Every byte with a meaning is ASCII. Bytes from 0x80 up carry none:
  the query language requires no encoding.
- The grammar reads every value as bytes; its type decides what it
  means (a glob, a date).

## Notifications

A *notification* is passed as a list of *attributes*, each one byte
string:

```abnf
attribute  = name "=" lead *OCTET
lead       = %x00-20 / %x22-3B / %x3F-FF  ; not "!", "<", "=" or ">"
```

How the list is delimited is up to the transport, such as one
command-line argument per *attribute*. An *attribute* holding a byte
the transport can't carry is malformed (6), and the transport passes it
on as such instead of dropping it silently.

1. A *notification* describes a session; it never asks a question. Its
   values are concrete and taken as they are: no escapes, no sets, no
   globs, and any byte but an operator byte first.
2. The *name* and operator are read as in a *filter*: the operator is
   the whole run of `!`, `=`, `<` and `>` bytes after the *name*, and in
   a *notification* it is `=`. With no escapes, a value can't start with
   an operator byte, so a *filter* value that does (`a=\=b`) never
   matches.
3. A *notification* is a set: an *attribute* listed twice counts once.
   Several *attributes* of one *name* make several *single-valued
   notifications* (Matching 3): `topic=a topic=b`.
4. An *explicit* *attribute* replaces every *injected* *attribute* of
   the same *name*, so a caller can override what memo would inject.
5. A path value is absolute: it starts with `/`, or is `~` or starts
   with `~/`. It has no trailing `/` (but `/` itself) and no empty, `.`
   or `..` elements. Symlinks aren't resolved. A path value that breaks
   this is malformed (6). A path value under `$HOME` is written with
   `~` before matching (`/home/u/src` becomes `~/src`, `/home/u`
   becomes `~`), since shells expand an unquoted `path=~/...`. Under
   means at an element boundary: `/home/user` is not under `/home/u`.
   Values of other types keep `~` literal.
6. An *attribute* is **malformed** when it doesn't match `attribute`
   (`topic==a`, `topic!=a`, `topic=`), its value doesn't fit its
   *name*'s type, or it holds a byte the transport can't carry. memo
   doesn't guess what was meant.
   - For *covers*, a malformed *explicit* *attribute* is left out and
     the result reports it. When its *name* can be read, it still
     replaces the *injected* *attributes* of that *name*. By monotonicity
     (Requirement 6), the result is then a subset of the correct one.
   - For *overlaps*, a malformed *explicit* *attribute* is an error.
     *Overlaps* is not monotone, so leaving the *attribute* out would let
     memos *overlap* that the correct *notification* rules out.
   - A malformed *injected* *attribute* is left out, for *covers* and
     *overlaps* alike, and reported as the problem `injected` in a
     `BROKEN:` line (output, Reports).

   How the report reaches the caller is not part of the query language.

## Types

Values are typed: strings, paths, dates, times of day, datetimes and
booleans.

A type belongs to a *name*, never to a single value or *constraint*, so
nothing in a *filter* or a *notification* spells it out. This spec fixes
the types of the built-in *names*: `date` is a date, `time` a time of
day, `path` a path, and every `capability.*` *name* a boolean (Matching
6). An `@` *name*'s type is its extension's (Extensions). Every other
*name* is a string. A store declares no types.
*Classification* *attributes* are strings: *foci* name categories, which
are [nominal](https://en.wikipedia.org/wiki/Level_of_measurement) and
need no order. A value in a *filter* that doesn't fit its *name*'s type
is an error; for a *notification*, see Notifications.

Dates, times of day and datetimes are written as in
[RFC 3339](https://www.rfc-editor.org/rfc/rfc3339#section-5.6), a profile
of [ISO 8601](https://en.wikipedia.org/wiki/ISO_8601), with no extensions.
All three are ordered.

| type | RFC 3339 rule | example |
|---|---|---|
| date | `full-date` | `2026-10-15` |
| time of day | `partial-time` | `22:00:00` |
| datetime | `date-time` | `2026-10-15T07:00:00Z`, `2026-10-15T09:00:00+02:00` |

- `T` and `Z` are upper case, and `T` is never replaced by a space.
- Seconds are required, as in RFC 3339; fractional seconds are allowed.
  Seconds of `60` and the offset `-00:00` are invalid.
- A datetime always carries `Z` or an offset, so it names one instant. A
  date or a time of day carries none: it is local, in a timezone that is
  not part of the query language.

A memo valid from one date until another constrains `date`:
`date>=2026-10-01 date<=2026-12-31`. A window across midnight is two
*filters*:

```
time>=22:00:00
time<06:00:00
```

Booleans are `true` and `false`.

Two values are compared after their escapes are removed, by their type's
equality. Strings, paths, dates and booleans are equal when their bytes
are. Times of day are equal when they are the same time, so trailing
zeros in fractional seconds don't count (`22:00:00` is `22:00:00.0`).
Datetimes are equal when they name the same instant
(`2026-10-15T07:00:00Z` is `2026-10-15T09:00:00+02:00`).

Paths: a *filter* writes a path under `$HOME` with `~` (`~/src`), since
a *notification*'s paths are rewritten that way (Notifications 5).

## Matching

1. A memo *covers* a *notification* when any of its *filters* does. A
   memo's *filters* are ORed and the *constraints* in a *filter* ANDed, so
   a memo is a condition in
   [disjunctive normal form](https://en.wikipedia.org/wiki/Disjunctive_normal_form).
2. A *filter* *covers* a *notification* when the *notification* meets every
   *constraint* in it, *constraints* on the same *name* included.[^siena]
3. A *notification* with several *attributes* of one *name* stands for the
   set of its **single-valued notifications**, one for each combination
   across *names*. A *filter* *covers* the *notification* when it *covers*
   one of them. Multiple *foci* are therefore *alternatives*. Telling the
   reader of an instruction which of them it applies to is not part of the
   query language.
4. *Constraints*, met by a *single-valued notification* when:
   - `NAME=VALUE`: its *attribute* NAME has VALUE.
   - `NAME!=VALUE`: it has an *attribute* NAME, and its value isn't VALUE.
   - `NAME={A,B}` (a **set constraint**): its *attribute* NAME has one of
     the set's values. `NAME!={A,B}`: it has an *attribute* NAME, and its
     value is none of them.
   - `NAME<VALUE`, `NAME<=VALUE`, `NAME>VALUE`, `NAME>=VALUE`, for
     ordered types: its *attribute* NAME compares so with VALUE. An
     ordering *constraint* on a *name* of an unordered type is an error.

   A *constraint* on a *name* the *notification* has no *attribute* of is
   not met, whatever its operator (superset matching).
5. Two `=` *constraints* with different literal values on one *name*
   can't be met together; write them as two *filters* or as a *set
   constraint*.
6. A property of the session whose value is a set is modelled as one
   boolean *attribute* per member, under a common prefix. The source
   that knows the whole set injects every member, the absent ones as
   `false`. For example, the session's capabilities are `capability.*`
   *attributes*, so a *filter* tests an unavailable capability with
   `=false` (`capability.shell=false`).
7. Values in `=`, `!=` and *set constraints* may be globs (see Globs).

## Overlaps

*Covers* asks whether a memo applies to the session a *notification*
describes. *Overlaps* asks whether it could apply to a session that agrees
with the *notification* on every *name* the *notification* has, whatever the
session's other *attributes* are: with `topic=memos`, every memo about
memos *overlaps*, whatever else it constrains. Which of the two a use of
memo needs is not part of the query language.

1. A **completion** of a *single-valued notification* adds *attributes* for
   *names* it has no *attribute* of, each with a value a *notification*
   can hold for that *name*. It never adds to a *name* the
   *notification* already has. The
   *notification* is a *completion* of itself.
2. A *filter* *overlaps* a *notification* when it *covers* some *completion*
   of one of the *notification*'s *single-valued notifications*. A memo
   *overlaps* a *notification* when any of its *filters* does.
3. Every *filter* that *covers* a *notification* *overlaps* it. When the
   *notification* has an *attribute* of every *name* a *filter* constrains,
   the two are the same.

For example, `topic=memos activity=coding` *overlaps* `topic=memos`, and
`topic=memos activity={}` doesn't: no value of `activity` is in an empty
set.

A shortcut for computing it: drop every *constraint* on a *name* the
*notification* has no *attribute* of, and check whether what's left
*covers* the *notification*. The shortcut is slightly wrong. It also
accepts *filters* whose *constraints* on a missing *name* can't be met
together (`activity={}`, or `date>2026-12-01 date<2026-11-01`), which the
definition rejects. For every *filter* that can be met the two agree.

The idea is the possible answer from databases with incomplete
information: an answer in at least one of the complete databases an
incomplete one stands for, where *covers* is the certain answer, true in
all.[^certain] Siena calls the same shape relevance: two sets of
notifications that intersect.[^siena]

## Globs

A glob is a value pattern; *filters* only, never *notifications*. It
covers Siena's string operators: `a*` is prefix, `*a` suffix, `*a*`
substring and `*` any.[^siena] A backslash makes the next byte literal
(`\*`).

- Strings follow
  [POSIX pattern matching](https://pubs.opengroup.org/onlinepubs/9799919799/utilities/V3_chap02.html#tag_19_14)
  (sections 2.14.1 and 2.14.2): `*` matches any string, the empty one
  included; `?` one byte; `[...]` one byte from a bracket expression.
  Patterns match byte by byte: a range in a bracket expression covers
  the byte values between its ends, and a character class holds only
  ASCII bytes.
- Paths follow
  [gitignore's pattern format](https://git-scm.com/docs/gitignore#_pattern_format)
  for `*` and `**`: `*` and `?` don't match `/`, and neither does a
  bracket expression; a trailing `/**` matches everything inside, at
  any depth, but not the directory itself; `/**/` matches zero or more
  directories. A leading `.` gets no special
  treatment. Unlike gitignore, a pattern always matches the whole value:
  `foo` never matches `~/x/foo`. A directory and everything inside it is
  a *set constraint* of `~/x` and `~/x/**`.
- Dates, times of day, datetimes and booleans take no globs; an
  unescaped glob byte in one is an error.
- Ordering *constraints* take no globs; an unescaped glob byte in one is
  an error.

## Lookups

A *lookup* is written in an instruction, which is free-form text in
any format. In ABNF over bytes, as in Grammar:

```abnf
lookup     = %s"`memo:" ( list / get ) "`"
list       = %s"list" [ ":" rname ]
get        = %s"get:" written
written    = wattr *( 1*WSP wattr )
wattr      = rname "=" rfirst *( rchar / escape )
rname      = 1*rnamechar
rnamechar  = %x00-08 / %x0B-1F / %x22 / %x24-29 / %x2B / %x2D-3B
           / %x40-5A / %x5E-5F / %x61-7A / %x7C / %x7E-FF
           ; any byte but HTAB LF SP ! # * , < = > ? [ \ ] ` { }
rfirst     = rnamechar / "#" / escape
rchar      = %x00-08 / %x0B-1F / %x21-29 / %x2B / %x2D-3E / %x40-5A
           / %x5E-5F / %x61-7A / %x7C / %x7E-FF
           ; any byte but HTAB LF SP * , ? [ \ ] ` { }
```

1. The backticks delimit the *lookup*, so it ends unambiguously in
   prose and reads as code in markdown. A backtick (0x60) inside one is
   reserved: *names* contain none, and a value escapes it.
2. `` `memo:get:N` `` asks for the memos that *cover* the *notification*
   N. N is written as a *filter* of `=` *constraints* only: the same
   separators and escapes, no *set constraints*, no globs. Removing the
   escapes from each *constraint* gives an *attribute* of the
   *notification*, which Notifications then applies to.
3. `` `memo:list` `` asks for the *names* a session passes to find memos,
   each with its type: every *name* a *listed filter* constrains, except
   those memo injects. `` `memo:list:N` `` asks for N's type and the
   values *listed filters* name for N. N runs to the closing backtick, so
   it may contain `:`.
4. The **listed filters** are the *filters* that *overlap* the
   *notification* of the session's *injected* *attributes*, so a listing
   leaves out what can't apply to the session (another account, a date
   that has passed). Each *filter* counts on its own: with the
   *filters* `arch=amd64 topic=x` and `topic=y`, a session with
   `arch=arm64` lists `y` and not `x`.
5. The values a *filter* names for N are the values of its
   *constraints* on N, whatever their operator; a *set constraint*
   names its members. A glob is listed as a pattern: any value it
   matches can be passed. The listed values are the ones in use, not
   the ones that match: passing `finance` stops `topic!=finance` from
   matching, as its author meant. A value that isn't listed is still
   valid.
6. An agent needs an instruction saying what to do with a *lookup*.
   How it carries one out (a command, a tool call, a library call) is
   not part of the query language, and neither is how the answer is
   printed.

## Extensions

A *name* that starts with `@` (0x40) belongs to an extension, which
defines what it means: its type, its values, how it matches. The query
language defines none.

1. A *filter* with a *constraint* on an `@` *name* the implementation
   has no extension for never *covers* a *notification*, so it never
   *overlaps* one either and is never a *listed filter*. Leaving it
   out only removes memos, as with a malformed *attribute*
   (Notifications 6).
2. A *notification* *attribute* with such a *name* is valid.

## Deviations from the literature

1. A type belongs to a *name*. In Siena every attribute and constraint
   carries its own type; memo would need it spelled out on every
   *constraint*.
2. A *focus* is `NAME=VALUE`. In Ranganathan's facet analysis a focus is
   the value, one division within a facet; his foci come from schedules
   that belong to one facet, so the facet is implied. memo's values repeat
   across *facets*, so the *name* is written.[^raghavan] The value alone
   is a *term*, the word the Classification Research Group's facet
   analysis uses for what is sorted into facets.[^isko]
3. *Facets* are open, so they are not collectively exhaustive.

## Conformance cases

The examples in this spec are its conformance cases, as in
[CommonMark](https://github.com/commonmark/commonmark-spec): tests of the
query language extract them from this document and run them, and every
example refers back to the rule it tests. **Open**: the example format and
how rules are labelled, settled with the first implementation.

[^siena]: A. Carzaniga, D. S. Rosenblum, A. L. Wolf, "Design and
    Evaluation of a Wide-Area Event Notification Service", *ACM
    Transactions on Computer Systems* 19(3), 2001, sections 3.1-3.4.
    <https://www.cs.cornell.edu/people/egs/cs6460-spring10/siena-tocs.pdf>

[^dey]: The literature calls this context: "any information that can be
    used to characterize the situation of an entity" (A. K. Dey,
    "Understanding and Using Context", *Personal and Ubiquitous
    Computing* 5(1), 2001), as in context-aware recommender systems
    (G. Adomavicius, A. Tuzhilin, "Context-Aware Recommender Systems",
    *Recommender Systems Handbook*, Springer, 2011). memo says situation,
    since context means the model's context window here. Ranganathan's
    Space and Time facets are the subject's place and time, not the
    reader's.

[^certain]: T. Imieliński, W. Lipski, "Incomplete Information in Relational
    Databases", *Journal of the ACM* 31(4), 1984; possible answers as in
    L. Libkin, "Incomplete Information", lecture slides, 2018.
    <https://homepages.inf.ed.ac.uk/libkin/teach/beijing2018/incinf.pdf>

[^ranganathan]: S. R. Ranganathan, *Prolegomena to Library Classification*
    (3rd ed., 1967). Not yet read; definitions here follow secondary
    sources.

[^raghavan]: K. S. Raghavan, "Facet, Facet Analysis and Facet-Analytic
    Theory", *Annals of Library and Information Studies*, 2024: the terms
    have no universally accepted standard use.
    <https://or.niscpr.res.in/index.php/ALIS/article/view/8995>

[^isko]: ISKO Encyclopedia of Knowledge Organization, "Facet analysis",
    quoting B. C. Vickery: facet analysis sorts the terms of a field into
    homogeneous, mutually exclusive facets.
    <https://isko.org/cyclo/facet_analysis>
