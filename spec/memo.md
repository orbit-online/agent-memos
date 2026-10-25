# memo specification

Status: draft. This spec is normative: an implementation that disagrees
with it is wrong. A rule is stated in the indicative. The word "may"
grants a permission. Text labelled Informative states no requirement.

## Numbering

This spec has no version.

This spec specifies how the version of a spec is numbered.

A version is `MAJOR.MINOR`, two decimal numbers without leading zeros.
Corrections to the text that change no meaning don't change the
version number.

Within a major version of a spec that defines what is valid, a new minor
version only widens what is valid. What was valid keeps its meaning. Any
other change needs a new major version. Each spec defines what the same
meaning is for the things it specifies.

## Query language

Version: query 1.0.

### Query terms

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
- **Notification**: a set of attributes with concrete values that
  filters are matched against.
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

There are two kinds of attributes, which differ in what they describe.

- **Classification**: what an instruction is about. The attribute name
  of a classification attribute is a **facet**, its value a **term**,
  the attribute a **focus** (plural **foci**): `topic=memos`,
  `activity=coding`. Facets are open: a memo may introduce one without
  a registry.
- **Situation**: where and when an instruction is delivered, independent
  of what it is about,[^dey] such as `arch`, `path` or `date`.

The line between the two isn't sharp: a path can be what an instruction
is about as much as where it is delivered. Nothing in the query language
depends on it.

Attributes also differ in their source:

- **Explicit**: passed by the caller (`topic=memos`, `hook=startup`,
  `path=~/src/app`).
- **Injected**: added to the notification by the implementation,
  without the caller naming them (`date=2026-10-25`,
  `model=claude-opus-5-5`).

The query language doesn't specify which attributes are injected into
a call, or how they combine with its explicit attributes.

The two distinctions are independent: an attribute of either kind may be
explicit or injected.

### Query requirements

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

### Query versions

Versions are numbered as the Numbering spec
([numbering.md](numbering.md)) specifies. One version spans everything
this spec defines: filters, notifications and lookups.

1. The same meaning under two minor versions is:
   - for a filter: the notifications it covers and the notifications it
     overlaps are the same under both versions.
   - for a notification: it reads as the same attributes under both
     versions, with the same ones malformed ([Notifications
     4](#notifications)).
   - for a lookup: it has the same answer under both versions, over the
     same memos.
2. Filters, notifications and lookups are read at the version the
   implementation implements. A notification has no version.
3. The implementation defines how it reads a lookup written for an older
   version (rewriting it, supporting a single major version).

### Filters

The grammar below, in [ABNF](https://www.rfc-editor.org/rfc/rfc5234),
defines a filter. The terminal values of the grammar are bytes.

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
- Only the bytes the notation uses, line feed, and `[` and `]`, are
  reserved:
  - space and tab separate constraints;
  - a line feed is never part of a filter;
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
- Unescaped `*` and `?` form a glob ([Types](#types)).

### Types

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
([Notifications 4](#notifications)).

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

#### `string`

Every value fits `string`. Two `string` values are equal when their
bytes are.

A special `*` matches any sequence of bytes, the empty one included,
and a special `?` matches one byte.

#### `path`

A `path` value is absolute: it starts with `/`, or is `~` or starts
with `~/`. It has no trailing `/` (except `/` itself) and no empty,
`.` or `..` elements. Symlinks aren't resolved. Special bytes count as
literal bytes when a filter value is checked against this form:
`~/src/**` fits `path`, `src/*` doesn't.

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
`path` value starting with `~` makes a filter cover and overlap no
notification, and makes a notification attribute malformed
([Notifications 4](#notifications)). In values of other types, `~` is
literal.

Two `path` values are equal when their bytes are.

A special `*` or `?` matches as in a `string` value but never matches
`/`. A trailing `/**` matches the directory itself (`/` for `/**`) and
everything inside it, at any depth. `/**/` matches zero or more
directories. Any other `**` is two `*`. A leading `.` is matched like
any other byte.

#### `boolean`

The values that fit `boolean` are `true` and `false`. Two `boolean`
values are equal when their bytes are.

#### `number`

A value fits `number` when it matches this ABNF over bytes, as in
[Filters](#filters):

```abnf
number     = [ "-" ] int [ frac ]
int        = "0" / ( %x31-39 *DIGIT )
frac       = "." 1*DIGIT
```

`number` values are equal and ordered as the decimals they denote,
without rounding: `0.1` equals `0.10`, and `-0` equals `0`.

#### `version`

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

Two `version` values are equal when neither sorts before the other.

#### Date and time types

The date and time types are written as the rules of the same names in
[RFC 3339](https://www.rfc-editor.org/rfc/rfc3339#section-5.6), with no
extensions.

| type | example |
|---|---|
| `full-date` | `2026-10-15` |
| `partial-time` | `22:00:00` |
| `date-time` | `2026-10-15T07:00:00Z`, `2026-10-15T09:00:00+02:00` |

- `T` and `Z` are upper case. `T` is never replaced by a space.
- Seconds of `60` and the offset `-00:00` are invalid.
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

### Notifications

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

The **written attributes** of a written notification are its longest
runs of bytes without an unescaped space or tab. In a value, a backslash
makes the next byte literal. Reading a written attribute consumes its
escapes and yields an attribute: the attribute name and the bytes of its
value, every byte literal.

An attribute's **raw form** is its attribute name, `=`, and the bytes
of its value, every byte literal. Nothing in it is escaped.

Each transport defines how a call passes the written notification.
A transport that can't transmit a byte of a written attribute still
passes the attribute on, as malformed (4).

1. A notification is data, never a query. Its values are concrete:
   once read, they have no escapes, no sets and no globs. A value may
   start with any byte.
2. The attribute name of a written attribute is its longest leading run
   of bytes that `namechar` matches. The operator is read as in a filter
   ([Filters](#filters)). In a notification, the operator is `=`.
3. A notification is a set: an attribute listed twice counts once.
4. An attribute is **malformed** when its written attribute doesn't
   match `wattr` (`topic==a`, `topic!=a`, `topic=`), its value doesn't
   fit the type of its attribute name, or its written attribute contains
   a byte the transport can't transmit. The implementation doesn't
   repair a malformed attribute.
   - A malformed explicit attribute is omitted. The implementation
     reports it.
   - A malformed injected attribute is omitted, for covers and overlaps
     alike. Every malformed injected attribute is reported as the
     problem `injected`, with the attribute in raw form as its detail,
     whether or not it would have been part of the notification.

### Matching

#### Covers

1. A memo covers a notification when any of its filters does.
2. A filter covers a notification when the notification satisfies every
   constraint in it.
3. A notification with several attributes with the same attribute name
   represents the set of its **single-valued notifications**, one for
   each combination across attribute names. A filter covers the
   notification when it covers one of them.
4. A single-valued notification satisfies a constraint when:
   - `NAME=VALUE`: its attribute NAME has VALUE.
   - `NAME!=VALUE`: it has an attribute NAME, and its value isn't VALUE.
   - `NAME={A,B}`: its attribute NAME has one of the values in the set.
   - `NAME!={A,B}`: it has an attribute NAME, and its value is none of
     the values in the set.
   - `NAME<VALUE`, `NAME<=VALUE`, `NAME>VALUE`, `NAME>=VALUE`, for
     ordered types: its attribute NAME compares so with VALUE.

   `NAME={A,B}` and `NAME!={A,B}` are **set constraints**.

#### Overlaps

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

### Lookups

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
   glob is listed as a pattern: any value it matches can be passed.
6. The query language doesn't specify how an agent carries out a lookup
   (a command, a tool call, a library call) or how the answer is printed
   ([output](output.md)).

### Extensions

An attribute name that starts with `@` (0x40) belongs to an extension,
which defines its type, its values and how it matches. The query
language defines none.

1. When the implementation has no extension for an `@` attribute name, a
   filter that constrains that attribute name never overlaps a
   notification.
2. A notification attribute with such an attribute name is valid.

### Deviations from the literature

Informative.

1. A focus is `NAME=VALUE`. In Ranganathan's facet analysis a focus is
   the value, one division within a facet. His foci are drawn from
   schedules that belong to one facet, so the facet is implied. Values
   here repeat across facets, so the attribute name is
   written.[^raghavan] The value alone is a term. In the facet analysis
   of the Classification Research Group, a term is what is sorted into
   facets.[^isko]
2. Facets are open, so they are not collectively exhaustive.

## Store model

Version: model 1.0.

This spec specifies what a store contains and the meaning of its
contents, whatever encoding ([Model](#model)) the store is stored in,
such as txtar ([encodings/txtar.md](encodings/txtar.md)). Words the
query language ([query-language.md](query-language.md)) defines have the
same meaning in this spec.

### Store terms

- **Store**: zero or more memos and the store's own properties: its
  versions, name, description, imports, types, definitions and value
  sources.
- **Memo**: a memo as the query language defines it, with a slug,
  pragmas and annotations. Its filters are its `filter` pragmas
  ([Pragmas](#pragmas)).
- **Slug**: the name of a memo, unique within its store.
- **Pragma**: a property of a memo that an implementation acts on: its
  filters, its place relative to other memos, whether it is enabled.
- **Annotation**: a property of a memo for the people and tools
  maintaining it. An implementation never prints one.
- **Memo reference**: how a memo or a store names a memo ([Memo
  references](#memo-references)).
- **Encoding**: a form stores are stored in. An encoding maps every
  part of this model to its own form. It conforms to every rule of this
  spec. It may add rules of its own.
- **Blank line**: a line that is empty or contains only spaces (0x20)
  and tabs (0x09).

A store that is valid in one encoding has the same meaning in another
that can store it: converting a store between encodings changes no
meaning.

### Principle

This spec's rules reject a store, or a part of one, only for what is
ambiguous or harmful. What is merely pointless, such as a memo with no
filters, is valid. A linter may check for it. An encoding's rules
reject only on the same grounds.

### Store versions

Versions are numbered as the Numbering spec
([numbering.md](numbering.md)) specifies. A store's store model version
and query language version are determined by its memo version
([versions, Memo versions](versions.md#memo-versions)).

1. A store has the same meaning across minor versions when it contains
   the same memos with the same properties and has the same problems.
2. The lookups in a memo's instructions are written in the store's
   query language version.
3. A store's types, definitions and static values are read at the
   query language version the implementation implements.

### Store properties

| Property | Required | Value |
|---|---|---|
| memo version | yes | The memo version of the store ([versions, What a store states](versions.md#what-a-store-states)). |
| output version | yes | The output version of the store ([versions, What a store states](versions.md#what-a-store-states)). |
| name | yes | The store's name. |
| description | no | What the store contains, as prose. An implementation never prints it. |
| imports | no | Zero or more imports ([Imports](#imports)). |
| types | no | Zero or more types of attribute names ([Types](#types)). |
| definitions | no | Zero or more definitions ([Definitions](#definitions)). |
| static values | no | Zero or more attributes ([Value sources](#value-sources)). |
| injectors | no | Injectors for operating systems ([Injectors](#injectors)). |
| scripts | no | Zero or more named files an injector can run ([Injectors](#injectors)). |

#### Name

The name identifies the store. Nothing resolves it to a location. Two
stores with the same name are a problem ([Problems](#problems),
`duplicate-store`).

A name is one or more bytes other than line feed (0x0A) and carriage
return (0x0D). Two names are the same only if their bytes are.

#### Imports

An import names another store by its name. An import of a name no store
has is a problem ([Problems](#problems), `import`).

#### Typing

A type assigns an attribute name one of the query language's types
([query language, Types](query-language.md#types)). A store types an
attribute name at most once. An attribute name that starts with `@`
has no type in a store: its extension assigns it one ([query language,
Extensions](query-language.md#extensions)).

A definition of an attribute name ([Definitions](#definitions)), or an
attribute from the value sources of its store ([Value
sources](#value-sources)), whose attribute name the store doesn't type
is a problem ([Problems](#problems), `untyped`). A definition of a value
needs no type.

#### Definitions

A definition describes an attribute name or a value of one, as one line
of prose.

1. An attribute name that starts with `@` belongs to an extension
   ([query language, Extensions](query-language.md#extensions)). A store
   may define it or its values like any other.
2. A definition contains no line feed (0x0A) or carriage return (0x0D).
3. A store defines an attribute name at most once, and values that read
   the same ([query language, Filters](query-language.md#filters)) at
   most once.
4. A value is in filter notation ([query language,
   Filters](query-language.md#filters)), so it may be a glob or a set. A
   definition of a set is a separate definition of each of its members.
   Whether a value fits the type of its attribute name is checked after
   merging stores, as 5 specifies.
5. The value a definition defines is checked against the type of its
   attribute name as the value of an `=` constraint is ([query language,
   Types](query-language.md#types)): `priority=high` and `priority=*`
   don't fit a `number`. A definition of a value that would be a problem
   as the value of an `=` constraint is broken ([Problems](#problems),
   `property`).
6. A definition defines the value it is written as ([query language,
   Filters](query-language.md#filters)): a definition of
   `repo=example/*` defines the glob, not the repos it matches.

### Memo properties

#### Slug

A slug contains no `/` (0x2F), line feed (0x0A) or carriage return
(0x0D). Every other byte is the author's choice. Two slugs are the
same only if their bytes are. An encoding may restrict slugs further.

#### Pragmas

| Pragma | Repeats | Value |
|---|---|---|
| `filter` | yes | A query-language filter. |
| `before` | yes | A memo reference: the memo to order this memo before ([output, Order](output.md#order)). |
| `after` | yes | A memo reference: the memo to order this memo after ([output, Order](output.md#order)). |
| `state` | no | `enabled` or `disabled`. A memo without a `state` pragma is enabled. |

1. A memo's filters are ORed ([query language, Covers
   1](query-language.md#covers)). They are ordered as in the store.
2. Memos that are neither absent ([Absent memos](#absent-memos)) nor
   omitted ([Problems](#problems)) are ordered by their pragmas. Memos
   whose `before` and `after` pragmas place each before the other,
   directly or through other such memos, form a **cycle**. A memo is
   **ordered before** another when it has a `before` pragma referring to
   the other, or the other has an `after` pragma referring to it,
   directly or through other such memos, unless the two are in one
   cycle.

#### Annotations

| Annotation | Repeats | Value |
|---|---|---|
| `rationale` | yes | Why the instructions exist, as prose. |

#### Instructions

The text an implementation prints for the memo, in any form: prose,
Markdown, YAML or anything else. Missing instructions are empty.

#### Absent memos

A memo is **absent** from answers when:

- it is disabled ([Pragmas](#pragmas));
- its instructions are empty or contain only spaces (0x20), tabs (0x09),
  line feeds (0x0A) and carriage returns (0x0D); or
- an extension's rule makes it absent.

An absent memo is in no answer to a lookup and has no listed filter
([query language, Lookups 4](query-language.md#lookups)). A memo
reference to it resolves as if the memo didn't exist.

In every other way it is part of its store. It is checked for problems
like any other memo. Its slug counts toward uniqueness within its store.

### Extension properties

A store or a memo may have properties whose names start with `@`. They
belong to an extension. An implementation without that extension
ignores them. That extension specifies whether one repeats. An extension
property's value may be a memo reference. It resolves as any other memo
reference does.

### Memo references

A memo reference is **qualified** when it names the store the memo is
in, and **unqualified** when it names only a slug. An unqualified memo
reference refers to a memo in the store that contains it.

A memo reference that resolves to no memo is valid.

### Memo order

A store orders its memos. Each encoding specifies how they are ordered.
The implementation orders its stores. The **store order** is
the order of the memos across stores: stores in that order, and the
memos of one store as the store orders them. It is never derived from
slugs or store names.

### Injected attributes

A call's injected attributes ([query language,
Model](query-language.md#model)) and the types of its attribute names
come from the stores. The implementation assigns no
type and injects no attribute of its own, except through an extension
([query language, Extensions](query-language.md#extensions)).

#### Value sources

A store has two value sources: its static values and its injector. A
store's injected attributes are every attribute from either of them.
Several attributes with the same attribute name are alternatives ([query
language, Covers 3](query-language.md#covers)).

- A **static value** is an attribute written in the store.
- An **injector** is a program the implementation runs, with its
  arguments, to obtain attributes ([Injectors](#injectors)).

#### Injectors

A store may have an injector for Linux, for macOS, for Windows, for
every operating system but Windows, and for any operating system. The
implementation runs at most one injector of a store. It runs the first
of these that the store has:

- the injector for the operating system the implementation runs on;
- the injector for every operating system but Windows, except on
  Windows;
- the injector for any operating system.

1. An injector's program is a script the store carries, or else the
   program the operating system finds for its name as a command. A
   store carries zero or more scripts, each a named file.
   - Except on Windows, a script names its interpreter in a first line
     that starts with `#!`, which the operating system reads.
   - On Windows, the extension of the name of the script selects the
     interpreter: `.ps1` runs under PowerShell, `.cmd` and `.bat` under
     `cmd.exe`.
   - A script without its interpreter selected so can't start, and its
     injector fails (6).

   The implementation runs the program without a shell.
2. The injector inherits the implementation's environment, with these
   variables added:
   - `MEMO_TRANSPORT`: the transport the call came through ([query
     language, Model](query-language.md#model)), `cli` for a command
     line and `mcp` for the Model Context Protocol. The implementation
     names any other transport.
   - `MEMO_MCP_META`: for a call through the Model Context Protocol at
     protocol version 2026-07-28 or later, the call's `_meta` object as
     JSON. It contains the client's name and version.
3. The injector writes its attributes to standard output, one line each,
   in raw form ([query language,
   Notifications](query-language.md#notifications)). One carriage return
   (0x0D) right before the line feed is dropped. A blank line
   ([Model](#model)) is skipped.
4. A line without `=`, or with an attribute name the query language
   can't read ([query language, Filters](query-language.md#filters),
   `name`), is the problem `injector`, with the line as its detail. A
   line whose attribute name starts with `@` belongs to its extension.
   Without the extension, the line is ignored and not reported.
5. A line `NAME=PROBLEM DETAIL` on standard error is the problem
   PROBLEM, with a detail that names the store, the attribute name NAME
   and DETAIL. Any other text on standard error is one `injector`
   problem with that text as its detail, also when the injector
   succeeds.
6. An injector **fails** when it exits with a status other than zero,
   when it can't start, or when it runs past the implementation's time
   limit. The implementation chooses the time limit. A failed injector
   injects no attributes, not even those it wrote. Its failure is the
   problem `injector`, with a detail that says why.
7. The implementation may refuse to run a store's injector. A refused
   injector injects no attributes. Each refusal is the problem
   `refused`. A refusal never depends on the name a store states, since
   any store can state any name.

### Merging stores

Several attributes from one store, or from the call, may have the same
attribute name. Stores are therefore merged per attribute name: all of a
notification's attributes with one attribute name come from one store,
or from the call.

1. A store **claims** each attribute name it types ([Types](#types)),
   whether or not its value sources have an attribute with it. A store
   with a `mistyped` type ([Problems](#problems)) still claims the
   attribute name.
2. The **last claimant** of an attribute name is the last store that
   claims it, in store order ([Memo order](#memo-order)). The type of
   the attribute name, its definition and its injected attributes are
   those of the last claimant. Earlier stores' types, definitions and
   attributes for that attribute name are ignored. When the last
   claimant has no attribute with that attribute name, the notification
   has none from any store, also when the injector of the last claimant
   failed or was refused.
3. An attribute name that no store claims has the type `string`.
4. For each attribute name the call passes, the explicit attributes
   with that attribute name replace the injected attributes of the last
   claimant. A malformed explicit attribute whose attribute name can be
   read ([query language, Notifications
   4](query-language.md#notifications)) replaces them too.
5. A definition of a value doesn't make its store claim the attribute
   name. Definitions of values are merged per attribute name and value:
   a store's definition of a value replaces an earlier store's
   definition of a value that reads the same ([query language,
   Filters](query-language.md#filters)). When a store claims an
   attribute name with a type other than that of the previous store
   that claims it, the earlier stores' definitions of its values are
   ignored.
6. A store that claims an attribute name with a type other than that of
   the previous store that claims it is a problem (`retyped`). A
   definition that replaces an earlier store's definition (2, 5) and
   differs from it in any byte is a problem (`redefined`).

### Store problems

An implementation that finds a problem in a store omits the part the
table names, reports the problem by its name, and uses the rest. This
section applies to every rule this spec calls a problem. Omitting a
memo, a filter, an attribute or a type only ever removes instructions
from what the implementation prints: it never adds one or changes the
text of one. An encoding or the Versions spec names the
problems its own rules add. This section applies to them.

A store omitted as a whole participates in neither `duplicate-store`
nor imports.

A **broken property** is one with a value its rules reject, or a
property this spec doesn't define, other than an extension property
([Extension properties](#extension-properties)).

| Problem | Rule | Omitted |
|---|---|---|
| `store` | A missing or broken name, a broken description, or a store property this spec doesn't define, other than an extension property ([Extension properties](#extension-properties)). | The property. For a missing or broken name, the store as a whole. |
| `duplicate-store` | A store has the same name as one before it in store order ([Memo order](#memo-order)). | The later store. |
| `pragmas` | A broken pragma, including a filter with a problem under the query language ([query language, Model](query-language.md#model)), or a memo property this spec doesn't define, other than an extension property. | The memo. For a broken filter, only that filter is omitted, since filters are ORed. |
| `property` | A broken import, definition, injector, script or annotation, or a type for an `@` attribute name. | The property. |
| `import` | An import of a name no store has ([Imports](#imports)). | Nothing. A qualified memo reference to a store of that name resolves to nothing. |
| `mistyped` | A type the implementation can't read: malformed, or a type it doesn't know ([Types](#types)). | When the store is the last claimant of the attribute name ([Merging stores 2](#merging-stores)): the attribute name, meaning every filter that constrains it, every attribute with it, and every definition of it or its values. Otherwise nothing. The store still claims the attribute name. |
| `untyped` | A definition of an attribute name, or an attribute, whose attribute name its store doesn't type ([Types](#types)). | The definition or the attribute. |
| `retyped` | A store types an attribute name differently from the previous store that claims it ([Merging stores 6](#merging-stores)). | Nothing. |
| `redefined` | A definition replaces an earlier store's definition that differs from it ([Merging stores 6](#merging-stores)). | Nothing. |
| `injector` | An injector fails, writes a line to standard output that isn't an attribute, or writes text to standard error that isn't a problem line ([Injectors 4 to 6](#injectors)). | For a failure, the injector's attributes. For a line on standard output, the line. Otherwise nothing. |
| `refused` | The implementation refuses to run an injector ([Injectors 7](#injectors)). | The injector's attributes. |
| `cycle` | A cycle ([Pragmas 2](#pragmas)). | Nothing. |

The detail of a problem names the store, then the memo or property. For
a `cycle` problem, it names every memo of the cycle by its store and
slug, in store order. For a `retyped` or `redefined` problem, it names
both stores. A detail names a store by its name, or, for a store with
a missing or broken name, by where the implementation found it. The
output spec specifies how problems are shown ([output,
Reports](output.md#reports)).

### Linting

Valid but likely mistakes, which linters may check:

1. A memo with no filter, which never matches.
2. A memo whose instructions make it absent ([Absent
   memos](#absent-memos)).
3. A memo reference that resolves to no memo.
4. An attribute name or value with an empty definition.
5. A definition of an attribute name or value no filter uses, and an
   attribute name or value used by a filter that no store defines.
6. A store whose memo version is older than that of a store it imports.
7. A store with an injector for any operating system beside injectors
   for Windows and for every operating system but Windows: it never
   runs.
8. A `version` value in a store, in a filter, a definition or a static
   value, whose release components don't all start with a digit
   ([query language, `version`](query-language.md#version)).
9. A memo whose `before` or `after` pragma refers to itself.

## Output

Version: output 1.0.

This spec specifies what the answer to a lookup (`` `memo:get:N` ``, ``
`memo:list` `` or `` `memo:list:N` ``) contains and how it is laid out.
Words the query language ([query-language.md](query-language.md)) and
the store model ([store-model.md](store-model.md)) define have the same
meaning in this spec.

Stores are portable between implementations, so a store's instructions
can tell a reader only what this spec specifies about the answer. The
implementation defines these ([query language, Lookups
6](query-language.md#lookups)): how a lookup is carried out, how its
answer reaches the reader ([Transport](#transport)), flags, diagnostics
outside the answer, other commands, and files that deliver answers ahead
of time to a reader that can't carry out a lookup.

### Output terms

- **Reader**: the agent or person that acts on the output.
- **User**: the person who maintains the stores and the setup of the
  implementation.
- **Result**: the memos a lookup returns: for `` `memo:get:N` ``, the
  memos that cover the notification of a call whose explicit attributes
  are N ([query language, Lookups 2](query-language.md#lookups)); for
  `` `memo:list` `` and `` `memo:list:N` ``, the memos with a listed
  filter ([query language, Lookups](query-language.md#lookups)). A memo
  absent from answers ([store model, Absent
  memos](store-model.md#absent-memos)) is never in a result.
- **Block**: one memo's instructions in the output.
- **Scope**: what a block applies to, as the reader is told.
- **Scope line**: the line that states a scope.
- **Report line**: a line of an answer that describes a malformed
  explicit attribute ([query language, Notifications
  4](query-language.md#notifications)) or a problem ([query language,
  Model](query-language.md#model)).

### Output requirements

Informative. Each requirement names the rules that follow from it.

1. **Attribution.** The reader can tell what each block applies to,
   since one call can return memos from several fields.
   ([Scope](#scope).)
2. **Context economy.** A `get` answer contains only blocks, scope lines
   and report lines or `OK`. A `list` answer contains only its lines and
   report lines or `OK`. Neither contains memo names, stores, markers or
   attributes the reader can't act on. ([Layout 4](#layout), [Scope
   1](#scope), [Reports 4](#reports), [Listings](#listings).)
3. **Determinism.** The same call over the same stores in the same store
   order prints the same bytes. ([Order](#order).)
4. **Document shape.** Blocks that share a scope are grouped under one
   scope line. The scopes form a tree of broader and narrower ones.
   Unless pragmas order them otherwise, the output is ordered by that
   tree, the way subsections follow their section. Apart from that,
   memos are printed in store order ([store model, Memo
   order](store-model.md#memo-order)). The output then has the shape of
   a document. ([Order 2 and 3](#order).)
5. **Versions.** This spec has a version, so instructions written for
   one version of the output can be migrated to another, or rejected
   when they can't. ([Versions](#versions).)
6. **Degradation.** A malformed attribute, or a problem in one memo or
   store, never empties the answer: the implementation omits the
   malformed attribute ([query language,
   Notifications 4](query-language.md#notifications)), what is broken
   ([store model, Problems](store-model.md#problems)) or what it can't
   transmit ([Transport](#transport)), prints a report line for it, and
   answers with the rest. ([Reports](#reports),
   [Transport](#transport).)

### Output versions

Versions are numbered as the Numbering spec
([numbering.md](numbering.md)) specifies.

1. Within a major version, a new minor version changes output only in
   ways that keep instructions written for an older minor correct.
   Anything else needs a new major version.
2. An answer is printed at one version, the version of the
   implementation.

### Scope

A scope informs the reader of what a block applies to.

1. A memo's scope is built from its filters that cover the call's
   notification. Each becomes a **clause**: the filter's
   constraints, written as in the filter, without those on attribute
   names whose attributes in the notification are all injected.
2. A scope is **narrower** than another, and the other **broader**, when
   it applies only where the other applies too. The formal name is
   subsumption.[^subsumption] The words narrower and broader are those
   of a thesaurus.[^skos] Narrower is checked on the constraints, not on
   what they match. First, each `=` set constraint `NAME={A,B}` is
   expanded into one clause per member. Then the check finds a scope
   narrower than another when each of its clauses has all the
   constraints of some clause of the other. Two constraints are the same
   when they have the same attribute name and the same operator, and
   their values read the same ([query language,
   Filters](query-language.md#filters)). `activity=coding language=go`
   is narrower than `activity=coding`, `topic=memos` than
   `topic={memos,nix}`, and every scope than `general`.
3. Two scopes are the same when each is narrower than the other.
4. A clause narrower than another clause of the same scope is dropped.
   Of two that are each narrower than the other, the clause of the later
   filter is dropped.
5. A scope with one empty clause is written `general`. Otherwise its
   clauses are joined by ` | `, in the order of the memo's filters
   ([store model, Pragmas](store-model.md#pragmas)). The constraints in
   each clause are joined by a space, as in a filter.
6. Within a clause, constraints that more blocks of the answer
   share are ordered first. Constraints that equally many blocks share
   keep their order in the filter.

### Order

The result's memos are ordered as follows.

1. When a memo is ordered before another ([store model,
   Pragmas](store-model.md#pragmas)) and both are in the result, the
   memo is printed before the other.
2. The answer's scopes form a tree. `general` is the root. The
   candidate parents of a scope are the other scopes in the answer that
   it is narrower than ([Scope 2](#scope)). Its parent is a candidate
   that no other candidate is narrower than. The place of a scope in
   store order is that of its earliest memo ([store model, Memo
   order](store-model.md#memo-order)). When several candidates qualify,
   the parent is the one earliest in store order. Siblings are ordered
   by store order. The tree is read in
   [pre-order](https://en.wikipedia.org/wiki/Tree_traversal#Pre-order,_NLR):
   a scope, then everything below it, then its next sibling.
3. A block **waits on** another block that is ordered before it and
   not yet printed. A block is available when it waits on no block.
   The current scope is the scope of the block printed last. Before the
   first block there is no current scope. The next block is the
   earliest available block, in store order, of the current scope. When
   the current scope has none, the next block is the earliest available
   block of the first scope in pre-order that has an available block
   and no block that waits on a block of another scope. When no scope
   qualifies, it is the earliest available block of the first scope in
   pre-order that has an available block.

### Layout

Every line an answer prints ends in a line feed (0x0A).

1. A `get` answer starts as [Reports 4](#reports) specifies: its report
   lines, or `OK` when there are none. The result's blocks follow in
   order. One empty line separates each block from the next.
2. A block is the memo's instructions ([store model,
   Instructions](store-model.md#instructions)) with each carriage return
   (0x0D) before a line feed removed, then leading and trailing blank
   lines ([store model, Model](store-model.md#model)) removed, then a
   final line feed removed.
3. Right before the first block, and right before every block whose
   scope differs from the scope of the previous block, a scope line is
   printed: `SCOPE: ` followed by the scope of that block as [Scope 5
   and 6](#scope) write it.
4. Nothing else is printed in a `get` answer: no memo slug, store, path
   or delimiter.

```
OK

SCOPE: general
Answer in English.

SCOPE: activity=coding
Run the formatter before committing.

SCOPE: activity=coding language=go
Wrap errors with fmt.Errorf("...: %w", err).

Start error messages lower-case.

SCOPE: topic=memos | activity=authoring
State each rule in general terms.
```

### Reports

Report lines describe what is wrong. There are two kinds. `MALFORMED:`
lines are about the reader's own call, which the reader can fix.
`BROKEN:` lines are about anything else, which the user has to fix.

1. An answer has one report line, `MALFORMED: REASON: ATTRIBUTE`, per
   written attribute of a malformed explicit attribute ([query language,
   Notifications 4](query-language.md#notifications)). Written
   attributes with the same bytes are counted once, however often they
   are passed. ATTRIBUTE is the written attribute ([query language,
   Notifications](query-language.md#notifications)) as the call passed
   it, escapes included, except for line feeds (4). The implementation
   defines how ATTRIBUTE shows a byte the answer's delivery can't
   transmit ([Transport](#transport)).
2. REASON is the first of these that applies:
   - `transport`: the attribute contains a byte the call's transport
     can't transmit ([query language,
     Notifications](query-language.md#notifications));
   - `syntax`: it doesn't match the query language's `wattr` rule;
   - `type TYPE`: its value doesn't fit the type of its attribute
     name, TYPE.

   Types are written `string`, `path`, `full-date`, `partial-time`,
   `date-time`, `boolean`, `number` and `version`.
3. The answer to a call has one report line, `BROKEN: PROBLEM: DETAIL`,
   for each problem ([query language, Model](query-language.md#model))
   present in the call that the user has to fix. PROBLEM is the name the
   problem's definition assigns it: in the [store model's
   Problems](store-model.md#problems), in an encoding, in the
   implementation, in another spec, or in an injector's report ([store
   model, Injectors 5](store-model.md#injectors)). DETAIL is printed
   last and names where the problem is. The implementation defines the
   form of DETAIL, beyond what the problem's definition requires it to
   name.
4. Report lines are always printed first, before any scope line:
   `MALFORMED:` lines in the order their written attributes were first
   passed, then `BROKEN:` lines in byte order. An answer with no report
   lines starts with the line `OK` instead. One empty line follows the
   report lines, or `OK`, when blocks or listing lines follow. A line
   feed in a report line's ATTRIBUTE or DETAIL is printed as `\n`, so
   every report line is one line. Byte order is judged on the lines as
   printed, without the line feed that ends them.

```
MALFORMED: syntax: topic==memos
MALFORMED: type full-date: date=2026-10-16T12:00:00Z
BROKEN: import: github.com/example/notes/go.memo imports github.com/example/team/conventions.memo

SCOPE: general
Answer in English.
```

### Listings

A `list` answer ([query language, Lookups 3 to
5](query-language.md#lookups)) prints a line for each attribute name or
attribute, followed by a comment when it has a tag or a definition (4).
Only the listed filters of the result's memos count.

1. `` `memo:list` `` prints each attribute name on a line of its own.
2. `` `memo:list:N` `` prints N's line as `` `memo:list` `` would, even
   when `` `memo:list` `` doesn't list N. Then it prints one line per
   value the listed filters name for N, as an attribute: `N=VALUE`.
   Values that read the same ([query language,
   Filters](query-language.md#filters)) are one value, printed on one
   line. VALUE is the value as read. Every reserved byte ([query
   language, Filters](query-language.md#filters)) in it that is literal
   is escaped, at any position. A backtick is escaped too ([query
   language, Lookups 1](query-language.md#lookups)), and so is `#` (4).
   Nothing else is escaped. When N is omitted ([store model,
   Problems](store-model.md#problems), `mistyped`), the answer has only
   its report lines, or `OK`.
3. Lines are ordered by the first listed filter that names them: by the
   store order of its memo ([store model, Memo
   order](store-model.md#memo-order)), then by its place among that
   memo's filters ([store model, Pragmas 1](store-model.md#pragmas)).
   Lines first named by the same filter are ordered by its constraints,
   then by the order of a set's members.
4. An attribute name's line has the tag `type=TYPE` when its type isn't
   `string` (TYPE as in [Reports 2](#reports)). An attribute's line has
   the tag `matching=glob` when its value is a glob. A comment starts
   with exactly ` # ` after the line, with no alignment across lines.
   When the line has tags, the comment then has `[KEY=VALUE ...]`, the
   tags separated by spaces. A space follows the brackets when a
   definition follows. The rest of the comment is a definition. A
   definition that starts with `[` is printed with a `\` before it.
5. The definition of an attribute name or of an attribute is the one
   that remains after merging stores ([store model, Merging
   stores](store-model.md#merging-stores)). The definitions of an
   attribute name that starts with `@`, and of its attributes, are
   listed only through its extension ([query language,
   Extensions](query-language.md#extensions)).

```
OK

topic # A system, tool or kind of artifact the work is about
activity
path # [type=path] The directory the work happens in
```

```
OK

activity
activity=writing # Prose about concepts and ideas that stands on its own
activity=authoring # Text that tells its reader what to do
```

```
OK

path # [type=path]
path=~/infra/clusters/prod
path=~/src/** # [matching=glob]
```

### Transport

The reader receives the bytes of the answer as this spec specifies them.
The implementation never changes a byte to make the answer fit the way
it delivers answers, except in a report line ([Reports 1 and
3](#reports)). It omits only what 1 and 2 specify.

1. When it can't transmit a byte of a memo's block, or of the scope of
   that memo as [Scope 5 and 6](#scope) write it, it answers as if the
   memo weren't in the result.
2. When it can't transmit a byte of a definition in a `list` answer, it
   omits that definition. When it can't transmit a byte of an
   attribute name or attribute, it omits that line and its
   definitions.
3. Whatever 1 and 2 omit is reported in a `BROKEN:` report line
   ([Reports 3](#reports)). The implementation names the problem.

### Reading instruction

An implementation that delivers answers other than through a lookup
provides the instruction for reading them.

Informative. The implementation words the instruction itself, at the
length a given reader needs.

The instruction builds on how the agent already reads the notation
([query language, Filters](query-language.md#filters) and
[Types](query-language.md#types)).

Whatever its wording, the instruction conveys:

1. A scope line applies to the blocks below it, up to the next one.
2. `general` applies to all work.
3. Constraints are written as in query language filters: `=` for that
   value, `!=` for everything but that value, `{a,b}` for any of them,
   globs, and `<`, `<=`, `>`, `>=` for ordered values.
4. A space joins constraints that must all be satisfied. ` | ` joins
   clauses of which one must be satisfied.
5. Values the implementation injects, and the caller doesn't pass,
   never appear in a scope.
6. Scopes form a tree of broader and narrower ones. The output is
   ordered by that tree, like sections and subsections. Apart from that,
   blocks keep the order their memos have in their stores.
7. `MALFORMED:` lines appear only at the start of an answer. Each
   reports that the call had a malformed attribute, which was omitted.
   The answer may therefore lack memos. The reason names what to fix.
8. `BROKEN:` lines appear right after those. Each reports that the setup
   has a problem the user needs to fix. The answer may lack instructions
   because of it.
9. `OK` as the first line signals that there is nothing to report.
10. In a `list` answer, ` # ` starts a line's comment: tags in
    brackets, then a definition. A `\` before a definition's leading `[`
    is not part of it. A line marked `matching=glob` represents any
    value it matches. Every other line, without its comment, can be
    copied unchanged into a lookup. An attribute name without a `type=`
    has the type `string`.

### Order procedure

Informative. The procedure below is one way to compute [Order](#order)
1 to 3. `memos` are the memos of the stores, without absent ones
([store model, Absent memos](store-model.md#absent-memos)) and omitted
ones ([store model, Problems](store-model.md#problems)). The scope rank
of a block is the place of its scope in the pre-order of [Order
2](#order). The store rank of a block is the place of its memo in store
order.

```
edges  = {(a, b) in memos × memos : a has a before pragma referring to b,
                                    or b has an after pragma referring to a}
comp   = the strongly connected components of (memos, edges)
cycles = the components with more than one memo
before = {(a, b) in result × result : comp[a] ≠ comp[b],
                                      comp[b] is reachable from comp[a]}

for each block b:
    waits[b] = |{a : (a, b) in before}|
    away[b]  = |{a : (a, b) in before, scope[a] ≠ scope[b]}|

current = none
while some block is unprinted:
    blocked = {scope[b] : b unprinted, away[b] > 0}
    next    = the unprinted block b with waits[b] = 0 that is least by
              (scope[b] ≠ current, scope[b] in blocked,
               scope rank of b, store rank of b), with false < true
    print next
    current = scope[next]
    for each b with (next, b) in before:
        waits[b] -= 1
        if scope[b] ≠ scope[next]:
            away[b] -= 1
```

Every component in `cycles` is a `cycle` problem. `before` is the
ordering of [Order 1](#order). `comp` drops the ordering among the
memos of a cycle. Reachability carries the ordering through memos
outside the result.

## Versions

This spec has no version. Each row of the table in [Memo
versions](#memo-versions) is a memo version.

This spec specifies the memo versions, which versions a store states,
and what an implementation does with a store whose versions differ from
the versions of the implementation. The specs it covers are the query
language ([query-language.md](query-language.md)), the store model
([store-model.md](store-model.md)), the output spec
([output.md](output.md)), and each encoding, such as txtar
([encodings/txtar.md](encodings/txtar.md)). The Numbering spec
([numbering.md](numbering.md)) specifies how versions are numbered.

### What a store states

- **Memo version**: the oldest memo version the store needs. A memo
  version names one store model version and one query language version
  ([Memo versions](#memo-versions)).
- **Output version**: the oldest output version its instructions were
  written for ([output, Versions](output.md#versions)).
- **Encoding version**: the oldest version of its encoding the store
  needs, as that encoding defines it.

A store's encoding specifies how the store states them.

### Memo versions

| Memo | Store model | Query language |
|---|---|---|
| 1.0 | 1.0 | 1.0 |

1. A new minor version of the store model or the query language
   requires a new minor memo version. A new major version of either
   requires a new major memo version.
2. A row, once published, never changes.

### Reading a store

1. An implementation rejects a store whose memo version or output
   version is missing, malformed, or of a major version the
   implementation doesn't support.
2. An implementation that supports only older minor memo versions of the
   same major uses the store, unless 1, 3 or 4 rejects it. Every part of
   the store that the implementation can't read is a problem and is
   omitted as the store model specifies ([store model,
   Problems](store-model.md#problems)), so a newer minor only ever
   removes instructions. The store also has a `version` problem
   ([Problems](#problems)).
3. An implementation that prints only an older minor output version
   rejects the store.
4. An implementation that can't read the store's encoding version
   rejects the store. This applies to a newer minor encoding version
   too.
5. A rejected store has a `version` problem ([Problems](#problems)).

### Version problems

This spec adds one problem to those of the store model ([store model,
Problems](store-model.md#problems)).

| Problem | Rule | Omitted |
|---|---|---|
| `version` | A version is missing, malformed or unsupported ([Reading a store](#reading-a-store)). | The store. For a newer minor memo version ([Reading a store 2](#reading-a-store)): nothing. |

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

[^subsumption]: As in description logics, where concept C is subsumed
    by D when every instance of C is an instance of D.
    <https://en.wikipedia.org/wiki/Description_logic>

[^skos]: Broader and narrower as in thesauri and SKOS: W3C, "SKOS Simple
    Knowledge Organization System Reference", Recommendation, 18 August
    2009, section 8, Semantic Relations.
    <https://www.w3.org/TR/skos-reference/#L1930>
