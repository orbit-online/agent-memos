# memo query language

Version: query 1.0. Status: draft. This spec is normative: an
implementation that disagrees with it is wrong. A rule is stated in the
indicative. The word "may" grants a permission. Text labelled
Informative states no requirement.

## Model

Each memo has filters. A memo applies to a call when any of its
filters matches the call's notification.

Informative. The matching model is borrowed from content-based
filtering in the Siena event notification service.[^siena] The words
facet and focus are borrowed from
[faceted classification](https://en.wikipedia.org/wiki/Faceted_classification).[^ranganathan]

A word set in bold is defined there and has that meaning throughout
this spec.

- **Attribute**: an attribute name and a value, written `NAME=VALUE`.
- **Attribute name**: what an attribute is called (`topic`, `date`). A
  notification may have several attributes with the same attribute name.
- **Call**: a request to an implementation.
- **Transport**: the means by which a call reaches the implementation
  and its answer reaches the caller (a command line, a tool call). A
  transport transmits bytes. Some transports can't transmit every byte.
- **Notification**: a set of attributes that filters are matched
  against. A notification is data: every value in it is concrete.
- **Memo**: instructions together with the filters that select them.
- **Filter**: a list of constraints. A filter can be thought of as a
  query.
- **Constraint**: an attribute name, an operator and a value
  (`topic=memos`, `topic!=finance`, `date>=2026-10-01`).
- **Covers**: a filter covers a notification when the notification
  satisfies it ([Covers](#covers)).
- **Overlaps**: a filter overlaps a notification when it covers some
  completion of it: the notification with attributes added for any
  attribute names it lacks ([Overlaps](#overlaps)).
- **Lookup**: a request written in an instruction, of two kinds
  ([Lookups](#lookups)): listing possible attribute names or values, and
  requesting the memos that cover a notification.
- **Alternatives**: things of which one is enough: the values of an `=`
  set constraint, a memo's filters, or a notification's attributes with
  the same attribute name ([Covers](#covers)).
- **Problem**: a fault the implementation finds while answering a call.
  A problem has a name and a detail that locates the fault.

There are two kinds of attributes. Matching treats both kinds alike.
They differ in what they describe.

- **Classification**: what an instruction is about. The attribute name
  of a classification attribute is a **facet**, its value a **term**,
  the attribute a **focus** (plural **foci**): `topic=memos`,
  `activity=coding`. Facets are open: a memo may introduce one without
  a registry.
- **Situation**: where and when an instruction is delivered, independent
  of what it is about,[^dey] such as `arch`, `path` or `date`.

The line between the two isn't sharp: a path can be what an instruction
is about as much as where it is delivered. Nothing in the query language
depends on it. Facet, focus and term are the words for what
instructions are classified by. Attribute name, attribute and value are
the words for the notation, and apply to every attribute.

Attributes also differ in who supplies them:

- **Explicit**: passed by the caller (`topic=memos`, `hook=startup`,
  `path=~/src/app`).
- **Injected**: added to the notification by the implementation,
  without the caller naming them (`date=2026-10-25`,
  `model=claude-opus-5-5`).

The query language doesn't specify which attributes are injected into
a call, or how they combine with its explicit attributes.

The two distinctions are independent: the implementation may inject a
classification attribute into a notification. An explicit attribute may
be a situation, such as `path` or `hook`.

## Requirements

Informative. Why the language is shaped the way it is. Each requirement
names the rules that follow from it.

1. **Portability.** Instructions written for one implementation work in
   another, whatever format it stores them in. ([Lookups](#lookups),
   [Versions](#versions).)
2. **Locality.** A memo states only the conditions that are relevant to
   its instruction. ([Covers 2](#covers): attributes a filter
   doesn't constrain are ignored.)
3. **Open vocabulary.** Facets and injected attributes can be added
   without a registry. A new attribute never stops memos written before
   it from matching. ([Model](#model); [Covers 2](#covers).)
4. **Gating on demand.** A filter that constrains a facet can only cover
   notifications containing that facet. ([Covers 4](#covers).)
5. **No combinatorial writing.** Neither a memo nor a call spells out
   combinations. Alternatives within an attribute name are written as a
   set constraint. Alternatives across attribute names are written as
   separate filters. A notification lists each attribute once.
   ([Covers 1, 3 and 4](#covers).)
6. **Monotonicity.** Adding an attribute to a notification never
   removes a memo that would otherwise be covered. No operator tests for
   the absence of a value. ([Covers 3 and 4](#covers).) Overlaps is not
   monotone, by design: a notification with more attributes has fewer
   completions.
7. **Union.** The memos that cover a notification are the union of the
   memos that cover each of its single-valued notifications, so results
   for each attribute can be computed independently and combined.
   ([Covers 3](#covers).)
8. **Could apply as well as applies.** Besides whether a memo covers a
   notification, the language answers whether the memo overlaps it.
   ([Overlaps](#overlaps).)
9. **Versions.** Every filter, notification and lookup is read at a
   known version, so a change to the language has a source and a target
   version. ([Versions](#versions).)

## Versions

Versions are numbered as the Versions spec ([versions.md](versions.md))
specifies. One version spans everything this spec defines: filters,
notifications and lookups.

1. The same meaning under two minor versions is:
   - for a filter: it covers a notification under one version exactly
     when it covers the notification under the other. It overlaps a
     notification under one version exactly when it overlaps the
     notification under the other.
   - for a notification: it reads as the same attributes under both
     versions. An attribute is malformed under one version exactly when
     it is malformed under the other ([Notifications
     5](#notifications)).
   - for a lookup: it has the same answer under both versions, over the
     same memos.

   A newly reserved byte needs a new major version, since values that
   use it unescaped would change meaning.
2. A notification has no version. It is read at the version the
   implementation implements.
3. A filter or a lookup is read at that version too. The implementation
   defines how it reads a lookup written for an older version (rewriting
   it, supporting a single major version).

## Filters

The grammar below, in [ABNF](https://www.rfc-editor.org/rfc/rfc5234),
defines a filter. The terminal values of the grammar are bytes. RFC 5234
section 2.4 delegates the encoding of terminal values to the
specification that uses ABNF.

```abnf
filter     = constraint *( 1*WSP constraint )
constraint = name operator value
name       = 1*namechar
namechar   = %x00-08 / %x0B-1F / %x22-29 / %x2B / %x2D-3B
           / %x40-5A / %x5E-5F / %x61-7A / %x7C / %x7E-FF
           ; any byte but HTAB LF SP ! * , < = > ? [ \ ] ` { }
operator   = "!=" / "<=" / ">=" / "=" / "<" / ">"
value      = set / ( first *( char / escape / glob ) )
first      = namechar / %x60 / escape / glob
set        = "{" [ item *( "," item ) ] "}"
item       = 1*( char / escape / glob )
char       = %x00-08 / %x0B-1F / %x21-29 / %x2B / %x2D-3E / %x40-5A
           / %x5E-7A / %x7C / %x7E-FF
           ; any byte but HTAB LF SP * , ? [ \ ] { }
escape     = "\" ( %x00-09 / %x0B-FF )
glob       = "*" / "?"
```

A value that the `value` rule matches is in **filter notation**.

- Notation is never ambiguous: a byte is escaped wherever it would
  otherwise be read with its meaning.
- Only the bytes the notation uses, and `[` and `]`, are reserved:
  - space and tab separate constraints;
  - a line feed ends a filter;
  - `=`, `!`, `<` and `>` form operators;
  - `\`, `,`, `{`, `}`, `*` and `?` have a meaning in values;
  - `[` and `]` have no meaning yet, so a value escapes them.

  Every other byte, control characters included, is literal.
- An attribute name has no escapes, so it contains none of the reserved
  bytes and no backtick ([Lookups 1](#lookups)). An attribute name
  starting with `@` belongs to an extension ([Extensions](#extensions)).
- The operator is the whole run of `!`, `=`, `<` and `>` bytes after the
  attribute name, and must be one of the six: `a<>b` is a problem
  (unknown operator `<>`). A value that starts with one of those bytes
  escapes it (`a<\=b`). After its first byte, a value may contain them.
- In a value, a backslash makes the next byte literal. That byte may
  be any byte but a line feed. There is no quoting.
- Reading a value consumes its escapes and set syntax (`\`, `{`, `,` and
  `}`). Each remaining byte is **literal** or **special**: an unescaped
  byte with a meaning in values is special, and every other byte is
  literal. Two values that aren't sets **read the same** when, after
  reading, their bytes are the same and the same bytes are special in
  both. For example, `rel\ease` and `release` read the same, and so do
  `rel\ease*` and `release*`. `a\*` and `a*` don't read the same.
- To compare a set with a value that isn't a set, the value is read as a
  set whose only member is that value. Two sets read the same when each
  member of either set reads the same as some member of the other. For
  example, `{a}`, `{a,a}` and `a` read the same.
- Braces only ever form a set, and only as the whole value. A brace
  anywhere else must be escaped. A value is never empty: `NAME=` is a
  problem. A set may be empty: an `=` constraint with the empty set
  (`NAME={}`) can't be satisfied.
- Unescaped `*` and `?` form a glob ([Types](#types)). An unescaped glob
  byte where globs aren't allowed ([Types](#types)) is a problem.
- Every byte with a meaning is ASCII. Bytes from 0x80 up have no
  meaning: the query language requires no encoding.
- The grammar reads every value as bytes. The type of a value
  determines how it is interpreted (as a glob, a date).

## Types

Values are typed: `string`, `path`, `boolean`, `number`, `version`, and
the **date and time types** `full-date`, `partial-time` and
`date-time`. The section of each type defines its form, when two of its
values are equal, and, where the type has them, its order and its
globs.

In a call, every attribute name has exactly one type. The query
language doesn't specify how types are assigned.

A value **fits** a type when it has the form the section of the type
defines. A value in a filter that doesn't fit the type of its attribute
name is a problem. In a set, each member is checked separately. In a
notification, such a value makes its attribute malformed
([Notifications 5](#notifications)).

A constraint with the operator `<`, `<=`, `>` or `>=` is an **ordering
constraint**. The **ordered** types are `number`, `version` and the
date and time types. An ordering constraint is a problem when its
attribute name has a type that isn't ordered or its value is a set.

When a constraint is checked ([Covers](#covers)), each value is first
read ([Filters](#filters)). The values are then compared by the
equality of their type, or, in an ordering constraint, by the order of
their type.

A glob always matches the whole value: `go*` doesn't match `ago`, and
`foo` doesn't match `~/x/foo`. `string` and `path` allow globs, and
their sections define how a glob matches. The other types listed here
don't. A glob in a value of one of them, or in an ordering constraint,
is a problem.

### `string`

Every value fits `string`. Two `string` values are equal when their
bytes are.

A special `*` matches any sequence of bytes, the empty one included,
and a special `?` matches one byte.

### `path`

A `path` value is absolute: it starts with `/`, or is `~` or starts
with `~/`. It has no trailing `/` (except `/` itself) and no empty,
`.` or `..` elements. Symlinks aren't resolved. A filter's `path` value
that breaks this form is a problem. Special bytes count as literal
bytes for this check: `~/src/**` has the form, `src/*` doesn't.

A leading `~` denotes the home directory of the environment the
implementation runs in. Before matching, the implementation replaces it
with that directory, in the `path` values of filters, as read
([Filters](#filters)), and of notifications alike: `~/src` becomes
`/home/u/src`, and `~` becomes `/home/u`. The home directory is used as
found, with every trailing `/` removed. When the implementation can't
determine the home directory, a call with a `path` value starting with
`~` has the problem `home`. When the home directory, with every trailing
`/` removed, doesn't have the form of the `path` type or doesn't start
with `/`, such a call also has the problem `home`. In such a call, a
notification attribute with a `path` value starting with `~` is
malformed ([Notifications 5](#notifications)). In values of other types,
`~` is literal.

Two `path` values are equal when their bytes are.

A special `*` or `?` matches as in a `string` value but never matches
`/`. A trailing `/**` matches the directory itself (`/` for `/**`) and
everything inside it, at any depth. `/**/` matches zero or more
directories. Any other `**` is two `*`. A leading `.` is matched like
any other byte.

### `boolean`

The values that fit `boolean` are `true` and `false`. Two `boolean`
values are equal when their bytes are.

### `number`

A value fits `number` when it matches this ABNF over bytes, as in
[Filters](#filters):

```abnf
number     = [ "-" ] int [ frac ]
int        = "0" / ( %x31-39 *DIGIT )
frac       = "." 1*DIGIT
```

`number` values are equal and ordered as the decimals they denote,
without rounding: `0.1` equals `0.10`, and `-0` equals `0`.

### `version`

Every value fits `version`. Two `version` values are ordered in parts:

1. A value's **build metadata** starts at its first `+` and is
   ignored. Before it, the first `-` ends the **release** and starts
   the **pre-release**. A value without a `-` there has no
   pre-release.
2. The release and the pre-release are each split at every `.` into
   **components**.
3. A component is a sequence of **runs**, each a longest sequence of
   digits (`0` to `9`) or of other bytes. Two components are compared
   run by run, from the start:
   - two digit runs are compared as integers, leading zeros ignored;
   - two other runs are compared byte by byte, and a run that is a
     prefix of the other sorts first;
   - a digit run sorts before any other run (`5` before `latest`).

   When every pair of runs is equal, the component with fewer runs
   sorts first (`5` before `5a`).
4. Two releases are compared component by component. A missing
   component counts as `0`, so `5.5` equals `5.5.0`.
5. Of two values with equal releases, one with a pre-release sorts
   first. Two pre-releases are compared component by component as in
   3, and a missing component sorts first (`rc` before `rc.1`).

Two `version` values are equal when neither sorts before the other. As
`number` values `5.10` is less than `5.9`. As `version` values it is
greater.

### Date and time types

The date and time types are written as the rules of the same names in
[RFC 3339](https://www.rfc-editor.org/rfc/rfc3339#section-5.6), with no
extensions.

| type | example |
|---|---|
| `full-date` | `2026-10-15` |
| `partial-time` | `22:00:00` |
| `date-time` | `2026-10-15T07:00:00Z`, `2026-10-15T09:00:00+02:00` |

- `T` and `Z` are upper case. `T` is never replaced by a space.
- Seconds are required, as in RFC 3339. Fractional seconds are allowed.
  Seconds of `60` and the offset `-00:00` are invalid.
- A `date-time` always ends in `Z` or an offset, so it names one
  instant. A `full-date` or a `partial-time` has neither: it is local,
  in a timezone the query language doesn't specify.

A `full-date` value is equal to another when their bytes are. A
`partial-time` value is equal to another when they are the same time,
so trailing zeros in fractional seconds don't count (`22:00:00` is
`22:00:00.0`). A `date-time` value is equal to another when they name
the same instant (`2026-10-15T07:00:00Z` is
`2026-10-15T09:00:00+02:00`).

The earlier value sorts first: a `full-date` by its date, a
`partial-time` by its time of day, a `date-time` by its instant.

With `date` declared a `full-date`, a memo valid from one date until
another constrains it: `date>=2026-10-01 date<=2026-12-31`. With `time`
declared a `partial-time`, a memo valid from 22:00 until 06:00 has two
filters:

```
time>=22:00:00
time<06:00:00
```

## Notifications

A call passes a notification in its **written form**, which the
implementation reads. In ABNF over bytes, as in [Filters](#filters):

```abnf
written    = wattr *( 1*WSP wattr )
wattr      = name "=" wfirst *( wchar / escape )
wfirst     = namechar / escape
wchar      = %x00-08 / %x0B-1F / %x21-29 / %x2B / %x2D-3E / %x40-5A
           / %x5E-5F / %x61-7A / %x7C / %x7E-FF
           ; any byte but HTAB LF SP * , ? [ \ ] ` { }
```

A written notification has no sets, no globs and no unescaped backtick
([Lookups 1](#lookups)). Its **written attributes** are its longest runs
of bytes without an unescaped space or tab. In a value, a backslash
makes the next byte literal. Reading a written attribute consumes its
escapes and yields an attribute: the attribute name and the bytes of its
value, every byte literal. Lookups and listing lines ([output,
Listings](output.md#listings)) use the same form, so an agent copies an
attribute unchanged from one to another, or into a call.

An attribute's **raw form** is its attribute name, `=`, and the bytes
of its value, every byte literal. Nothing in it is escaped.

Each transport defines how a call passes the written notification.
A transport that can't transmit a byte of a written attribute still
passes the attribute on, as malformed (5).

1. A notification is data, never a query. Its values are concrete:
   once read, they have no escapes, no sets and no globs. A value may
   start with any byte.
2. The attribute name of a written attribute is its longest leading run
   of bytes that `namechar` matches. The operator is the whole run of
   `!`, `=`, `<` and `>` bytes after the attribute name. In a
   notification, the operator is `=`.
3. A notification is a set: an attribute listed twice counts once.
   Several attributes with the same attribute name make several
   single-valued notifications ([Covers 3](#covers)): `topic=a
   topic=b`.
4. A `path` value that doesn't have the form of the `path` type
   ([`path`](#path)) is malformed (5). In a `path` value of that form, a
   leading `~` is expanded ([`path`](#path)).
5. An attribute is **malformed** when its written attribute doesn't
   match `wattr` (`topic==a`, `topic!=a`, `topic=`), its value doesn't
   fit the type of its attribute name, or its written attribute contains
   a byte the transport can't transmit. The implementation doesn't
   repair a malformed attribute.
   - A malformed explicit attribute is omitted. The implementation
     reports it. By monotonicity ([Requirements 6](#requirements)), the memos
     that cover the notification are then a subset of those that cover
     the correct one.
   - A malformed injected attribute is omitted, for covers and overlaps
     alike. Every malformed injected attribute is reported as the
     problem `injected`, with the attribute in raw form as its detail,
     whether or not it would have been part of the notification.

## Matching

### Covers

1. A memo covers a notification when any of its filters does. A
   memo's filters are ORed. The constraints in a filter are ANDed. A
   memo is therefore a condition in
   [disjunctive normal form](https://en.wikipedia.org/wiki/Disjunctive_normal_form).
2. A filter covers a notification when the notification satisfies every
   constraint in it.
3. A notification with several attributes with the same attribute name
   represents the set of its **single-valued notifications**, one for
   each combination across attribute names. A filter covers the
   notification when it covers one of them. Multiple attributes with
   the same attribute name are therefore alternatives.
4. A single-valued notification satisfies a constraint when:
   - `NAME=VALUE`: its attribute NAME has VALUE.
   - `NAME!=VALUE`: it has an attribute NAME, and its value isn't VALUE.
   - `NAME={A,B}`: its attribute NAME has one of the values in the set.
   - `NAME!={A,B}`: it has an attribute NAME, and its value is none of
     the values in the set.
   - `NAME<VALUE`, `NAME<=VALUE`, `NAME>VALUE`, `NAME>=VALUE`, for
     ordered types: its attribute NAME compares so with VALUE.

   `NAME={A,B}` and `NAME!={A,B}` are **set constraints**. A constraint
   is satisfied only when the notification has an attribute with its
   attribute name, whatever its operator (superset matching).
5. Values in `=`, `!=` and set constraints may be globs
   ([Types](#types)).

### Overlaps

1. A **completion** of a single-valued notification is the
   notification with zero or more attributes added. Each added attribute
   has an attribute name the notification has none of, and a value a
   notification can have for that attribute name.
2. A filter overlaps a notification when it covers some completion of
   one of the single-valued notifications of the notification. A memo
   overlaps a notification when any of its filters does.

For example, the filter `topic=memos activity=coding` overlaps the
notification `topic=memos`, and the filter `topic=nix activity=coding`
doesn't.

## Lookups

A lookup is written in an instruction, which is free-form text in any
format. In ABNF over bytes, as in [Filters](#filters), where `%s"..."`
denotes a case-sensitive string
([RFC 7405](https://www.rfc-editor.org/rfc/rfc7405)):

```abnf
lookup     = %s"`memo:" ( list / get ) "`"
list       = %s"list" [ ":" name ]
get        = %s"get:" written   ; Notifications
```

Only text in an instruction that matches `lookup` is a lookup.

1. The backticks delimit the lookup. A backtick (0x60) inside one is
   reserved: attribute names contain none, and a value escapes it.
2. `` `memo:get:N` `` requests the memos that cover the notification of
   a call whose explicit attributes are N. N is a written notification
   ([Notifications](#notifications)), read as the notification of a
   call is read.
3. `` `memo:list` `` requests the attribute names a caller passes to
   find memos, each with its type: every attribute name any listed
   filter (4) constrains, except the attribute names of the call's
   injected attributes.

   `` `memo:list:N` `` requests the type of N and the values any listed
   filter names for N. N runs to the closing backtick, so it may contain
   `:`.
4. The **listed filters** are the filters that overlap the notification
   whose attributes are the call's injected attributes, so a listing
   excludes what those attributes rule out (another account, a date that
   has passed). Each filter counts on its own: with the filters
   `arch=amd64 topic=x` and `topic=y` and the injected attribute
   `arch=arm64`, `` `memo:list:topic` `` lists `y` and not `x`.
5. The values a filter names for N are the values of its constraints on
   N, whatever their operator. A set constraint names its members. A
   glob is listed as a pattern: any value it matches can be passed. The
   listed values are the ones in use, not the ones that match: passing
   `finance` stops `topic!=finance` from matching. A value that isn't
   listed is still valid.
6. An agent needs an instruction that tells it what to do with a
   lookup. The query language doesn't specify how the agent carries one
   out (a command, a tool call, a library call) or how the answer is
   printed ([output](output.md)).

## Extensions

An attribute name that starts with `@` (0x40) belongs to an extension,
which defines its type, its values and how it matches. The query
language defines none.

1. When the implementation has no extension for an `@` attribute
   name, a filter that constrains that attribute name never overlaps a
   notification. Such a filter therefore never covers a notification and
   is never a listed filter.
2. A notification attribute with such an attribute name is valid.

## Deviations from the literature

Informative.

1. A focus is `NAME=VALUE`. In Ranganathan's facet analysis a focus is
   the value, one division within a facet. His foci are drawn from
   schedules that belong to one facet, so the facet is implied. Values
   here repeat across facets, so the attribute name is
   written.[^raghavan] The value alone is a term. In the facet analysis
   of the Classification Research Group, a term is what is sorted into
   facets.[^isko]
2. Facets are open, so they are not collectively exhaustive.

[^siena]: A. Carzaniga, D. S. Rosenblum, A. L. Wolf, "Design and
    Evaluation of a Wide-Area Event Notification Service", *ACM
    Transactions on Computer Systems* 19(3), 2001, sections 3.1-3.4.
    <https://www.cs.cornell.edu/people/egs/cs6460-spring10/siena-tocs.pdf>

[^dey]: The literature calls this context: "any information that can be
    used to characterize the situation of an entity" (A. K. Dey,
    "Understanding and Using Context", *Personal and Ubiquitous
    Computing* 5(1), 2001), as in context-aware recommender systems
    (G. Adomavicius, A. Tuzhilin, "Context-Aware Recommender Systems",
    *Recommender Systems Handbook*, Springer, 2011). This spec uses the
    word situation, since context here denotes the model's context
    window. Ranganathan's Space and Time facets are the place and time
    of the subject, not of the reader.

[^ranganathan]: S. R. Ranganathan, *Prolegomena to Library Classification*
    (3rd ed., 1967).

[^raghavan]: K. S. Raghavan, "Facet, Facet Analysis and Facet-Analytic
    Theory", *Annals of Library and Information Studies*, 2024: the terms
    have no universally accepted standard use.
    <https://or.niscpr.res.in/index.php/ALIS/article/view/8995>

[^isko]: ISKO Encyclopedia of Knowledge Organization, "Facet analysis",
    quoting B. C. Vickery: facet analysis sorts the terms of a field into
    homogeneous, mutually exclusive facets.
    <https://isko.org/cyclo/facet_analysis>
