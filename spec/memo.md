# memo specification

Status: draft. This spec is normative: an implementation that disagrees with it
is wrong. A rule is stated in the indicative. The word "may" grants a
permission. Text labelled Informative states no requirement. A word set in bold
is defined there and has that meaning throughout this spec.

## Query language

### Query terminology

Each memo has filters. A memo applies to a call when it covers the notification
of the call ([Covers](#covers)).

- **Attribute**: an attribute name and a value, written `NAME=VALUE`.
- **Attribute name**: what an attribute is called (`topic`, `date`). A
  notification may have several attributes with the same attribute name.
- **Call**: a request to an implementation, made by a **caller**.
- **Transport**: the means by which a call reaches the implementation and its
  answer reaches the caller (a command line, a tool call). A transport transmits
  bytes. Some transports can't transmit every byte.
- **Notification**: a set of attributes with concrete values that filters are
  matched against.
- **Memo**: instructions together with the filters that select them.
- **Filter**: a list of constraints.
- **Constraint**: an attribute name, an operator and a value (`topic=memos`,
  `topic!=finance`, `date>=2026-10-01`).
- **Covers**: a filter covers a notification when the notification satisfies it
  ([Covers](#covers)).
- **Overlaps**: a filter overlaps a notification when it covers some completion
  of the notification ([Overlaps](#overlaps)).
- **Lookup**: a request written in an instruction, of two kinds
  ([Lookups](#lookups)): listing possible attribute names or values, and
  requesting the memos that cover a notification.
- **Alternatives**: things of which one is enough: the values of an `=` set
  constraint, the filters of a memo, or the attributes in a notification with
  the same attribute name ([Covers](#covers)).
- **Problem**: a fault the implementation finds while answering a call. A
  problem has a name and a detail that locates the fault. A problem in a filter
  is the problem `pragmas` ([Store problems](#store-problems)).

There are two kinds of attributes, which differ in what they describe.

- **Classification**: what an instruction is about. The attribute name of a
  classification attribute is a **facet**, its value a **term**, the attribute a
  **focus** (plural **foci**): `topic=memos`, `activity=coding`. Facets are
  open: a memo may introduce one without a registry.
- **Situation**: where and when an instruction is delivered, independent of what
  it is about,[^dey] such as `arch`, `path` or `date`.

Nothing in the query language depends on the line between the two.

Attributes also differ in their source:

- **Explicit**: passed by the caller (`topic=memos`, `hook=startup`,
  `path=~/src/app`).
- **Injected**: added by the implementation, without the caller naming them
  (`date=2026-10-25`, `model=claude-opus-5-5`).

The store model specifies which attributes are injected into a call and how they
combine with its explicit attributes ([Merging stores](#merging-stores)).

The two distinctions are independent: a classification or situation attribute
may be explicit or injected.

### Deviations from the literature

Informative. The matching model is borrowed from content-based filtering in the
Siena event notification service.[^siena] The words facet and focus are borrowed
from [faceted
classification](https://en.wikipedia.org/wiki/Faceted_classification).[^ranganathan]

1. A focus is `NAME=VALUE`. In Ranganathan's facet analysis a focus is the
   value, one division within a facet. His foci are drawn from schedules that
   belong to one facet, so the facet is implied. Values here repeat across
   facets, so the attribute name is written.[^raghavan] The value alone is a
   term. In the facet analysis of the Classification Research Group, a term is
   what is sorted into facets.[^isko]
2. Facets are open, so they are not collectively exhaustive.

### Query requirements

Informative. Why the language is shaped the way it is. Each requirement names
the rules that follow from it.

1. **Familiar notation.** Filters and notifications use notation that people and
   agents already know. Instructions on the notation only confirm existing
   expectations. ([Filters](#filters), [Types](#types).)
2. **Portability.** Instructions written for one implementation work in another,
   whatever format it stores them in. ([Lookups](#lookups),
   [Versions](#versions).)
3. **Locality.** A memo states only the conditions that are relevant to its
   instruction. ([Covers 2](#covers): attributes a filter doesn't constrain are
   ignored.)
4. **Open vocabulary.** Facets and injected attributes can be added without a
   registry. A new attribute never stops memos written before it from matching.
   ([Query terminology](#query-terminology), [Covers 2](#covers).)
5. **Gating on demand.** A filter that constrains a facet can only cover
   notifications containing that facet. ([Covers 4](#covers).)
6. **No combinatorial writing.** Neither a memo nor a call spells out
   combinations. Alternatives within an attribute name are written as a set
   constraint. Alternatives across attribute names are written as separate
   filters. A notification lists each attribute once. ([Covers 1, 3 and
   4](#covers).)
7. **Monotonicity.** Adding an attribute to a notification never removes a memo
   that would otherwise be covered. No operator tests for the absence of a
   value. ([Covers 3 and 4](#covers).) Overlaps is not monotone, by design: a
   notification with more attributes has fewer completions.
8. **Union.** The memos that cover a notification are the union of the memos
   that cover each of its single-valued notifications, so results for each
   attribute can be computed independently and combined. ([Covers 3](#covers).)
9. **Could apply as well as applies.** The language answers whether a memo
   overlaps a notification, as well as whether it covers it.
   ([Overlaps](#overlaps).)
10. **Versions.** Every filter, notification and lookup is read at a known
    version, so a change to the language has a source and a target version.
    ([Versions](#versions).)

### Filters

The grammar below, in [ABNF](https://www.rfc-editor.org/rfc/rfc5234), defines a
filter. The terminal values of the grammar are bytes.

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

- Notation is never ambiguous: a byte is escaped wherever it would otherwise be
  read with its meaning.
- The reserved bytes are line feed, `[`, `]` and the bytes the notation uses:
  - space and tab separate constraints;
  - a line feed is never part of a filter;
  - `=`, `!`, `<` and `>` form operators;
  - `\`, `,`, `{`, `}`, `*` and `?` have a meaning in values;
  - `[` and `]` are kept for a later version.

  Every other byte, control characters included, is literal.
- An attribute name has no escapes, so it contains none of the reserved bytes
  and no backtick ([Lookups 1](#lookups)).
- The operator is the longest sequence of `!`, `=`, `<` and `>` bytes right
  after the attribute name. An operator other than the six is a problem
  (`a<>b`). A value that starts with one of those bytes escapes it (`a<\=b`).
  After its first byte, a value may contain them.
- In a value, a backslash makes the next byte literal. There is no quoting.
- Reading a value consumes its escapes and set syntax (`\`, `{`, `,` and `}`).
  Each remaining byte is **literal** or **special**: an unescaped byte with a
  meaning in values is special, and every other byte is literal. Two values that
  aren't sets **read the same** when, after reading, their bytes are the same
  and the same bytes are special in both. For example, `rel\ease` and `release`
  read the same, and so do `rel\ease*` and `release*`. `a\*` and `a*` don't read
  the same.
- To compare a set with a value that isn't a set, the value is read as a set
  whose only member is that value. Two sets read the same when each member of
  either set reads the same as some member of the other. For example, `{a}`,
  `{a,a}` and `a` read the same.
- Braces only ever form a set, and only as the whole value. A brace anywhere
  else must be escaped. A value is never empty: `NAME=` is a problem. A set may
  be empty: an `=` constraint with the empty set (`NAME={}`) can't be satisfied.
- A special `*` or `?` makes a value a glob ([Types](#types)).

### Types

Values are typed: `string`, `path`, `boolean`, `number`, `version`, and the
**date and time types** `full-date`, `partial-time` and `date-time`. The section
of each type defines its form, when two of its values are equal, and, where the
type has them, its order and its globs.

In a call, every attribute name has exactly one type. The store model specifies
how types are assigned ([Typing](#typing), [Merging stores](#merging-stores)).
A filter that is valid in its own store may therefore be a problem when a later
store types its attribute name differently.

A value **fits** a type when, as read ([Filters](#filters)), it has the form the
section of the type defines. A value in a filter that doesn't fit the type of
its attribute name is a problem. In a set, each member is checked separately. In
a notification, such a value makes its attribute malformed ([Notifications
3](#notifications)).

A constraint with the operator `<`, `<=`, `>` or `>=` is an **ordering
constraint**. The **ordered** types are `number`, `version` and the date and
time types. An ordering constraint is a problem when its attribute name has a
type that isn't ordered or its value is a set.

When a constraint is checked ([Covers](#covers)), each value is first read
([Filters](#filters)). The values are then compared by the equality of their
type, or, in an ordering constraint, by the order of their type.

A value that contains a special `*` or `?` is a **glob**. A glob always matches
the whole value: `go*` doesn't match `ago`. `string` and `path` allow globs, and
their sections define how a glob matches. A value of any other type that is a
glob, and a glob in an ordering constraint, are problems.

#### `string`

Every value fits `string`. Two `string` values are equal when their bytes are.

A special `*` matches any sequence of bytes, the empty one included, and a
special `?` matches one byte.

#### `path`

A `path` value is a sequence of elements separated by `/`. It is **absolute**
when it starts with `/` or with the element `~`, and otherwise **relative**. A
relative value fits `path` only in a store. No element is empty or `.`, and
only the leading elements of a relative value are `..`. Symlinks aren't
resolved. Special bytes count as literal bytes when a filter value is checked
against this form.

A leading `~` denotes the home directory of the environment the implementation
runs in. The home directory is used as found, with every trailing `/` removed.
Before matching, the implementation replaces the leading `~` of every `path`
value in a filter or notification, as read ([Filters](#filters)), with the home
directory: `~/src` becomes `/home/u/src`, and `~` becomes `/home/u`. When the
implementation finds no home directory, or one that doesn't start with `/` or
doesn't have the form of the `path` type, a call with a `path` value starting
with `~` has the problem `home`. In such a call, a filter with a `path` value
starting with `~` covers and overlaps no notification, and a single-valued
notification with such an attribute satisfies no constraint on its attribute
name.

A store found in a directory has that directory as its **store directory**.
Reading a relative value ([Filters](#filters)) also replaces it with the path
it leads to from the store directory. A `..` leads to the parent directory.
When its store has no store directory, or a `..` would lead above `/`, a call
with a relative value has the problem `relative-path`. A filter with such a
value covers and overlaps no notification. A single-valued notification with
an attribute of such a value satisfies no constraint on its attribute name.

Two `path` values are equal when their bytes are.

A special `*` or `?` matches as in a `string` value but never matches `/`. A
trailing `/**` matches the directory itself (`/` for `/**`) and everything
inside it, at any depth. `/**/` matches zero or more directories. Any other `**`
is two `*`. A leading `.` is matched like any other byte.

#### `boolean`

The values that fit `boolean` are `true` and `false`. Two `boolean` values are
equal when their bytes are.

#### `number`

A value fits `number` when it matches this ABNF over bytes, as in
[Filters](#filters):

```abnf
number     = [ "-" ] int [ frac ]
int        = "0" / ( %x31-39 *DIGIT )
frac       = "." 1*DIGIT
```

`number` values are equal and ordered as the decimals they denote, without
rounding: `0.1` equals `0.10`, and `-0` equals `0`.

#### `version`

Every value fits `version`. Two `version` values are ordered in parts:

1. The **build metadata** of a value starts at the first `+` of the value and is
   ignored. Before it, the first `-` ends the **release** and starts the
   **pre-release**. A value without a `-` there has no pre-release.
2. The release and the pre-release are each split at every `.` into
   **components**.
3. A component is a sequence of **runs**, each a longest sequence of digits (`0`
   to `9`) or of other bytes. Two components are compared run by run, from the
   start:
   - two digit runs are compared as integers, leading zeros ignored;
   - two other runs are compared byte by byte, and a run that is a prefix of the
     other sorts first;
   - a digit run sorts before any other run (`5` before `latest`).

   When every pair of runs is equal, the component with fewer runs sorts first
   (`5` before `5a`).
4. Two releases are compared component by component. The shorter release is
   compared as if it ended in `0` components, and an empty component counts as
   `0`, so `5.5`, `5.5.0` and `5.5.` are equal.
5. When two values have equal releases, one with a pre-release sorts first. Two
   pre-releases are compared component by component as in 3. When the longer
   pre-release starts with the components of the shorter one, the shorter one
   sorts first (`rc` before `rc.1`).

Two `version` values are equal when neither sorts before the other.

#### Date and time types

The date and time types are written as the rules of the same names in [RFC
3339](https://www.rfc-editor.org/rfc/rfc3339#section-5.6), with no extensions.
A value fits only when it names a date or time that exists.

| type | example |
|---|---|
| `full-date` | `2026-10-15` |
| `partial-time` | `22:00:00` |
| `date-time` | `2026-10-15T07:00:00Z`, `2026-10-15T09:00:00+02:00` |

- `T` and `Z` are upper case. `T` is never replaced by a space.
- A value with seconds of `60` or the offset `-00:00` doesn't fit its type.
- A `full-date` or a `partial-time` is local, in a timezone the query language
  doesn't specify.

A `full-date` value is equal to another when their bytes are. A `partial-time`
value is equal to another when they are the same time, so trailing zeros in
fractional seconds don't count (`22:00:00` is `22:00:00.0`). A `date-time` value
is equal to another when they name the same instant (`2026-10-15T07:00:00Z` is
`2026-10-15T09:00:00+02:00`).

The earlier value sorts first: a `full-date` by its date, a `partial-time` by
its time of day, a `date-time` by its instant.

With `date` of type `full-date`, a memo valid from one date until another has
the filter `date>=2026-10-01 date<=2026-12-31`. With `time` of type
`partial-time`, a memo valid from 22:00 until 06:00 has two filters:

```
time>=22:00:00
time<06:00:00
```

### Notifications

A call passes a notification as a **written notification**, which the
implementation reads. The grammar below, in ABNF over bytes as in
[Filters](#filters), defines a written notification:

```abnf
written    = wattr *( 1*WSP wattr )
wattr      = name "=" wfirst *( wchar / escape )
wfirst     = namechar / escape
wchar      = %x00-08 / %x0B-1F / %x21-29 / %x2B / %x2D-3E / %x40-5A
           / %x5E-5F / %x61-7A / %x7C / %x7E-FF
           ; any byte but HTAB LF SP * , ? [ \ ] ` { }
```

The **written attributes** of a written notification are its longest sequences
of bytes without an unescaped space or tab. In a value, a backslash makes the
next byte literal. Reading a written attribute consumes its escapes and yields
an attribute: the attribute name and the bytes of its value, every byte literal.

The **raw form** of an attribute is its attribute name, `=`, and the bytes of
its value, every byte literal.

The implementation defines how a call passes the written notification through
each transport. A transport that can't transmit a byte of a written attribute
still passes the attribute on, as malformed (3).

1. The attribute name of a written attribute is its longest leading sequence of
   bytes that `namechar` matches. The operator is read as in a filter
   ([Filters](#filters)). In a notification, the operator is `=`.
2. A notification is a set: an attribute listed twice counts once.
3. An attribute is **malformed** when its written attribute doesn't match
   `wattr` (`topic==a`, `topic!=a`, `topic=`), its value doesn't fit the type of
   its attribute name, or its written attribute contains a byte the transport
   can't transmit. The implementation omits a malformed attribute. It reports a
   malformed explicit attribute ([Reports 1](#reports)). It reports every
   malformed injected attribute as the problem `injected`, whether or not the
   attribute would have been part of the notification ([Merging stores 2 and
   4](#merging-stores)). The detail names the store that injected the attribute,
   then the attribute in raw form.

### Matching

#### Covers

1. A memo covers a notification when any of its filters does.
2. A filter covers a notification when the notification satisfies every
   constraint in it.
3. The **single-valued notifications** of a notification are the notifications
   that keep exactly one of its attributes for each attribute name. A filter
   covers a notification when it covers one of them.
4. A single-valued notification satisfies a constraint when:
   - `NAME=VALUE`: the value of its attribute NAME equals VALUE or, when VALUE
     is a glob, matches it.
   - `NAME!=VALUE`: it has an attribute NAME, and it doesn't satisfy
     `NAME=VALUE`.
   - `NAME={A,B}`: it satisfies `NAME=A` or `NAME=B`.
   - `NAME!={A,B}`: it has an attribute NAME, and it satisfies `NAME!=A` and
     `NAME!=B`.
   - `NAME<VALUE`, `NAME<=VALUE`, `NAME>VALUE`, `NAME>=VALUE`, for ordered
     types: its attribute NAME compares so with VALUE.

   `NAME={A,B}` and `NAME!={A,B}` are **set constraints**.

For example, `topic!=a` covers `topic=a topic=b`, since `topic=b` satisfies it.

#### Overlaps

1. A **completion** of a single-valued notification is the notification with
   zero or more attributes added. Each added attribute has an attribute name the
   notification has none of, and a value a notification can have for that
   attribute name.
2. A filter overlaps a notification when it covers some completion of one of the
   single-valued notifications of the notification. A memo overlaps a
   notification when any of its filters does.
3. The implementation may limit the work of checking whether a filter overlaps a
   notification. A filter whose check exceeds that limit isn't listed, and the
   answer has the problem `overlap-limit`.

For example, the filter `topic=memos activity=coding` overlaps the notification
`topic=memos`, and the filter `topic=nix activity=coding` doesn't.

### Lookups

A lookup is written in an instruction, which is free-form text in any format.
The grammar below, in ABNF over bytes as in [Filters](#filters), defines a
lookup. In it, `%s"..."` denotes a case-sensitive string ([RFC
7405](https://www.rfc-editor.org/rfc/rfc7405)):

```abnf
lookup     = %s"`memo:" ( list / get ) "`"
list       = %s"list" [ ":" name ]
get        = %s"get:" written
```

`name` is the rule of [Filters](#filters), and `written` the rule of
[Notifications](#notifications).

Only text in an instruction that matches `lookup` is a lookup.

1. The backticks delimit the lookup. A backtick (0x60) appears inside a lookup
   only escaped, in a value: attribute names contain none.
2. `` `memo:get:N` `` requests the memos that cover the notification of a call
   whose explicit attributes are N. N is a written notification
   ([Notifications](#notifications)), read as the notification of a call is
   read.
3. `` `memo:list` `` requests the attribute names a caller passes to find memos,
   each with its type: every attribute name any listed filter (4) constrains,
   except the attribute names of the call's injected attributes.

   `` `memo:list:N` `` requests the type of N and the values any listed filter
   names for N.
4. The **listed filters** are the filters that overlap the notification whose
   attributes are the injected attributes of the call.
5. A filter names every attribute name it constrains. The values a filter
   names for N are the values of its constraints on N, whatever their operator.
   A set constraint names its members. A glob names itself, as a pattern.

### Extensions

An attribute name that starts with `@` (0x40) is reserved for extensions. An
extension may define its type, its values and how it matches. The query language
defines none.

1. When the implementation has no extension for an `@` attribute name, a filter
   that constrains that attribute name never overlaps a notification.
2. A notification attribute with such an attribute name is valid.

## Store model

### Store terminology

- **Store**: zero or more memos and the properties of the store ([Store
  properties](#store-properties)).
- **Slug**: the name of a memo, unique within its store.
- **Pragma**: a property of a memo that an implementation acts on: its filters,
  its place relative to other memos, whether it is enabled.
- **Annotation**: a property of a memo for the people and tools maintaining it.
- **Memo reference**: how a memo or a store names a memo ([Memo
  references](#memo-references)).
- **Encoding**: a form stores are stored in, such as txtar
  ([encodings/txtar.md](encodings/txtar.md)).
- **Blank line**: a line that is empty or contains only spaces (0x20) and tabs
  (0x09).
- **Line ending**: a line feed (0x0A), together with one carriage return (0x0D)
  right before it, if there is one.

### Encodings

An encoding maps every part of this model to its own form. It conforms to every
rule of this part. It may add rules of its own.

A store that is valid in one encoding has the same meaning in every other
encoding that can store it.

### Principle

The rules of this part reject a store, or a part of one, only for what is
ambiguous or harmful. What is merely pointless, such as a memo with no filters,
is valid. The rules of an encoding reject only on the same grounds.

### Store properties

| Property | Required | Value |
|---|---|---|
| version | yes | The version the store is written for ([Versions](#versions)). |
| name | yes | The name of the store. |
| description | no | What the store contains, as prose. |
| imports | no | Zero or more imports ([Imports](#imports)). |
| types | no | Zero or more types of attribute names ([Typing](#typing)). |
| documentation | no | Documentation of attribute names and values ([Documentation](#documentation)). |
| static values | no | Zero or more attributes ([Value sources](#value-sources)). |
| injectors | no | Zero or more of the injectors `linux`, `darwin`, `windows`, `unix` and `default` ([Injectors](#injectors)). |
| scripts | no | Zero or more named programs an injector can run ([Injectors](#injectors)). |

#### Name

The name identifies the store. Nothing resolves it to a location. Two stores
with the same name are a problem ([Store problems](#store-problems),
`duplicate-store`): the later one replaces the earlier one.

A name is one or more bytes other than line feed (0x0A) and carriage return
(0x0D). Two names are the same when their bytes are.

#### Imports

An import names another store by its name. An import of a name no store has is a
problem ([Store problems](#store-problems), `import`).

#### Typing

A type assigns an attribute name one of the types of the query language
([Types](#types)). A type that isn't one of them is a problem ([Store
problems](#store-problems), `unknown-type`). A store types an attribute name at
most once. A store that types an attribute name claims it ([Merging
stores](#merging-stores)): its injected attributes replace those of earlier
stores, also when it has none.

When the value sources of a store ([Value sources](#value-sources)) yield an
attribute with an attribute name the store doesn't type, that attribute is a
problem ([Store problems](#store-problems), `untyped`).

An attribute name that starts with `@` has no type in a store: an extension that
defines it may assign one ([Extensions](#extensions)). An attribute with such an
attribute name is never `untyped`.

#### Documentation

A store documents an attribute name or a value of one with one line of prose.

1. A store may document an attribute name that starts with `@`
   ([Extensions](#extensions)), or its values, like any other.
2. Documentation contains no line feed (0x0A) or carriage return (0x0D).
3. A store documents an attribute name at most once, and values that read the
   same ([Filters](#filters)) at most once.
4. A value is in filter notation ([Filters](#filters)), so it may be a glob or a
   set. The documentation of a set documents each of its members separately.
5. The documentation of a value documents the value it is written as
   ([Filters](#filters)): the documentation of `repo=example/*` documents the
   glob, not the repos it matches.

#### Value sources

A store has two value sources: its static values and its injectors
([Injectors](#injectors)). The injected attributes of a store are every
attribute from either of them.

- A **static value** is an attribute written in the store.
- An **injector** is a program and its arguments, which the implementation runs
  to obtain attributes ([Injectors](#injectors)).

#### Injectors

A store may have an injector for each of these names, from most to least
specific: `linux`, `darwin` (macOS) or `windows`, then `unix` (every operating
system but Windows), then `default` (any operating system). The implementation
runs the most specific injector the store has that applies to its operating
system.

1. An injector names its program. When the store has a script with that program
   name, the program is the script. Otherwise it is the program the operating
   system finds for that name as a command. A store has zero or more scripts,
   each a named program.

   The implementation runs the program without a shell. It runs in the working
   directory of the implementation, with standard input empty.
2. The injector inherits the environment of the implementation, with these
   variables added:
   - `MEMO_TRANSPORT`: the transport the call came through ([Query
     terminology](#query-terminology)), `cli` for a command line and `mcp` for
     the Model Context Protocol. The implementation names any other transport.
   - `MEMO_MCP_META`: for a call through the Model Context Protocol at protocol
     version 2026-07-28 or later, the `_meta` object of the call as JSON, when
     the call has one. Otherwise the environment of the injector has no
     `MEMO_MCP_META`.
   - `MEMO_BIN`: the directory that holds the scripts of the store, each as an
     executable file named by the name of the script.
3. The injector writes its attributes to standard output, one line each, in raw
   form ([Notifications](#notifications)). A line ending ([Store
   terminology](#store-terminology)) is not part of the attribute. A blank line
   ([Store terminology](#store-terminology)) is skipped. A line that starts with
   `UNSCOPED:` and a space, followed by one or more attribute names separated by
   single spaces, is an **unscoped line** ([Scope 1](#scope)).
4. A line without `=` other than an unscoped line, or with an attribute name the
   query language can't read ([Filters](#filters), `name`), is the problem
   `injector`, with the line as its detail. Without an extension that defines
   its attribute name, a line whose attribute name starts with `@` is ignored
   and not reported.
5. A line on standard error is a **problem line** when it is `NAME=PROBLEM`,
   optionally followed by a space and DETAIL. NAME is an attribute name
   ([Filters](#filters), `name`). PROBLEM is one or more bytes other than space
   (0x20). A problem line is the problem PROBLEM, with a detail that names the
   store, NAME and DETAIL. Any other text on standard error is one `injector`
   problem with that text as its detail, also when the injector succeeds.
6. An injector **fails** when it exits with a status other than zero, when it
   can't start, when it runs past the time limit of the implementation, or when
   it writes more than the output limit of the implementation. The
   implementation defines the time limit and the output limit. A failed injector
   injects no attributes, not even those it wrote. Its failure is the problem
   `injector`, with a detail that says why.
7. The implementation may refuse to run an injector of a store. A refused
   injector injects no attributes. Each refusal is the problem `refused`. A
   refusal never depends on the name of a store, since any store can have any
   name.

### Memo properties

A memo has a slug, pragmas, annotations and instructions. Its filters are its
`filter` pragmas ([Pragmas](#pragmas)).

#### Slug

A slug is one or more bytes other than `/` (0x2F), line feed (0x0A) and carriage
return (0x0D). Two slugs are the same when their bytes are. An encoding may
restrict slugs further.

#### Pragmas

| Pragma | Repeats | Value |
|---|---|---|
| `filter` | yes | A query-language filter. |
| `before` | yes | A memo reference: the memo to order this memo before ([Order](#order)). |
| `after` | yes | A memo reference: the memo to order this memo after ([Order](#order)). |
| `state` | no | `enabled` or `disabled`. A memo without a `state` pragma is enabled. |

1. The filters of a memo are ordered as in the store.
2. Memos that are neither absent ([Absent memos](#absent-memos)) nor omitted
   ([Store problems](#store-problems)) are ordered by their pragmas. A memo is
   **placed before** another when it has a `before` pragma referring to the
   other, or the other has an `after` pragma referring to it. A memo is
   **ordered before** another when it is placed before the other, directly or
   through other memos, and the other isn't placed before it in the same way.
   Memos placed before each other in that way form a **cycle**.

#### Annotations

| Annotation | Repeats | Value |
|---|---|---|
| `rationale` | yes | Why the instructions exist, as prose. |

#### Instructions

The text of the memo, in any form: prose, Markdown, YAML or anything else.
Missing instructions are empty.

#### Absent memos

A memo is **absent** from answers when:

- it is disabled ([Pragmas](#pragmas));
- its instructions are empty or contain only spaces (0x20), tabs (0x09), line
  feeds (0x0A) and carriage returns (0x0D); or
- a rule of an extension makes it absent.

An absent memo is in no answer to a lookup and has no listed filter ([Lookups
4](#lookups)). A memo reference to it resolves as if the memo didn't exist.

In every other way it is part of its store. It is checked for problems like any
other memo. Its slug counts toward uniqueness within its store.

### Extension properties

A store or a memo may have properties whose names start with `@`. They are
reserved for extensions. An implementation without an extension that defines
them ignores them. An extension that defines them specifies whether one repeats.
The value of an extension property may be a memo reference. It resolves as any
other memo reference does.

### Memo references

A memo reference is **qualified** when it names the store the memo is in, and
**unqualified** when it names only a slug. An unqualified memo reference refers
to a memo in the store that contains it.

A memo reference that resolves to no memo is valid.

### Memo order

Each encoding specifies how a store orders its memos. The implementation orders
its stores. The **store order** is the order of the memos across stores: stores
in that order, and the memos of one store as the store orders them. It is never
derived from slugs or store names.

### Merging stores

The stores determine the injected attributes of a call ([Query
terminology](#query-terminology)) and the types of its attribute names. The
implementation assigns no type and injects no attribute of its own, except
through an extension ([Extensions](#extensions)).

Stores are merged per attribute name: in a notification, the attributes with one
attribute name are either all injected by exactly one store or all explicit.

1. A store **claims** each attribute name it types ([Typing](#typing)), whether
   or not its value sources have an attribute with it. A store with an
   `unknown-type` type ([Store problems](#store-problems)) still claims the
   attribute name.
2. The **last claimant** of an attribute name is the last store that claims it,
   in store order ([Memo order](#memo-order)). The type of the attribute name
   and its injected attributes are those of the last claimant. When the last
   claimant has no attribute with that attribute name, the notification has
   none from any store, also when the injector of the last claimant failed or
   was refused.
3. An attribute name that no store claims has the type `string`.
4. For each attribute name the call passes, the explicit attributes with that
   attribute name replace the injected attributes of the last claimant. A
   malformed explicit attribute whose written attribute starts with an attribute
   name ([Notifications 1](#notifications)) and then `=` replaces them too.
5. Documenting doesn't make a store claim the attribute name. The documentation
   of an attribute name, and of each value of it, is that of the last store that
   documents it; values that read the same ([Filters](#filters)) are one value.
   When a store claims an attribute name with a type other than that of the
   previous store that claims it, the documentation of the name and its values
   in the earlier stores is ignored.
6. A store that claims an attribute name with a type other than that of the
   previous store that claims it is a problem (`retyped`). Documentation that
   replaces documentation in an earlier store (5) and differs from it in any
   byte is a problem (`redocumented`).

### Store problems

An implementation that finds a problem in a store omits the part the table
names, reports the problem by its name, and builds its answer from the rest.
This section applies to every rule this part calls a problem. Omitting a memo, a
filter, an attribute or a type only ever removes instructions from what the
implementation prints: it never adds one or changes the text of one. An encoding
names the problems its own rules add. This section applies to them.

A store omitted as a whole participates in neither `duplicate-store` nor
imports.

A **broken property** is one with a value its rules reject, or a property this
part doesn't define, other than an extension property ([Extension
properties](#extension-properties)).

| Problem | Rule | Omitted |
|---|---|---|
| `store` | A missing or broken name, a broken description, or a store property this part doesn't define, other than an extension property ([Extension properties](#extension-properties)). | The property. For a missing or broken name, the store as a whole. |
| `duplicate-store` | A store has the same name as one after it in store order ([Memo order](#memo-order)). | The earlier store. |
| `pragmas` | A broken pragma, including a filter with a problem under the query language ([Query terminology](#query-terminology)), or a memo property this part doesn't define, other than an extension property. | The memo. For a broken filter, only that filter is omitted, since the filters of a memo are alternatives. |
| `property` | A broken import, documentation, injector, script or annotation, or a type for an `@` attribute name. | The property. |
| `import` | An import of a name no store has ([Imports](#imports)). | Nothing. A qualified memo reference to a store of that name resolves to nothing. |
| `unknown-type` | A type that isn't one of the types of the query language ([Typing](#typing)). | When the store is the last claimant of the attribute name ([Merging stores 2](#merging-stores)): the attribute name, that is, every filter that constrains it, every attribute with it, and the documentation of it and of its values. Otherwise nothing. |
| `untyped` | An attribute from the value sources of a store whose attribute name the store doesn't type ([Typing](#typing)). | The attribute. |
| `retyped` | A store types an attribute name differently from the previous store that claims it ([Merging stores 6](#merging-stores)). | Nothing. |
| `redocumented` | Documentation replaces an earlier store's documentation that differs from it ([Merging stores 6](#merging-stores)). | Nothing. |
| `injector` | An injector fails, writes a line to standard output that isn't an attribute, or writes text to standard error that isn't a problem line ([Injectors 4 to 6](#injectors)). | For a failure, the attributes of the injector. For a line on standard output, the line. Otherwise nothing. |
| `refused` | The implementation refuses to run an injector ([Injectors 7](#injectors)). | The attributes of the injector. |
| `cycle` | A cycle ([Pragmas 2](#pragmas)). | Nothing. |
| `version` | The version of the store is missing, isn't of the form `MAJOR.MINOR`, or is one the implementation doesn't support ([Versions](#versions)). | The store. |

The detail of a problem names the store, then the memo or property. For a
`cycle` problem, it names every memo of the cycle by its store and slug, in
store order. For a `retyped` or `redocumented` problem, it names both stores. A
detail names a store by its name, or, for a store with a missing or broken name,
by where the implementation found it.

### Linting

Linters may check for the following cases, which are valid but likely
unintended. A linter reports a case under its name. Cases a linter checks
beyond these have names the linter defines. A case is checked against all the
stores of the implementation, so a store can have a case alongside some stores
and not alongside others.

| Case | Rule |
|---|---|
| `no-filter` | A memo with no filter, which covers no notification. |
| `empty` | A memo whose instructions make it absent ([Absent memos](#absent-memos)). |
| `dangling-reference` | A memo reference that resolves to no memo. |
| `empty-documentation` | An attribute name or value with empty documentation. |
| `unused-documentation` | Documentation of an attribute name or value no filter uses, unless the store that documents it types the attribute name ([Typing](#typing)). |
| `undocumented` | An attribute name that is used by a filter but is not documented in any store. |
| `version-mismatch` | A store whose version is older than that of a store it imports. |
| `unused-injector` | An injector that runs on no operating system ([Injectors](#injectors)). |
| `bad-version` | A `version` value in a store, in a filter, documentation or a static value, whose release components don't all start with a digit ([`version`](#version)). |
| `circular-reference` | A memo whose `before` or `after` pragma refers to itself. |
| `unfit-documentation` | Documentation of a value that doesn't fit the type of its attribute name, or that is a glob of a type without globs ([Types](#types)). |
| `unclaimed-documentation` | Documentation of an attribute name, or of a value of it, that neither the documenting store nor a store before it claims ([Merging stores 1](#merging-stores)). Attribute names that start with `@` are exempt. |
| `unsatisfiable` | A filter that overlaps no notification, so it covers none. A filter that constrains an attribute name that starts with `@` is exempt. |
| `overlap-limit` | A filter whose check whether it overlaps the empty notification exceeds the limit of the implementation ([Overlaps 3](#overlaps)), so whether it covers any notification is unknown. A filter that constrains an attribute name that starts with `@` is exempt. |

An encoding may define lint directives: comments that ignore cases by name. A
linter doesn't report a case a lint directive ignores. A name in a lint
directive that names no case, or that ignores none, is the case
`unused-ignore`, which no lint directive ignores. An encoding may let a lint
directive mark a name that is allowed to ignore none.

## Output

Stores are portable between implementations, so the instructions in a store can
tell a reader only what this part specifies about the answer. The implementation
defines these: how a lookup is carried out, how its answer reaches the reader
([Transport](#transport)), flags, diagnostics outside the answer, other
commands, and files that deliver answers ahead of time to a reader that can't
carry out a lookup.

### Output terminology

- **Reader**: the agent or person that acts on the output.
- **User**: the person who maintains the stores and the setup of the
  implementation.
- **Result**: the memos a lookup returns: for `` `memo:get:N` ``, the memos it
  requests ([Lookups 2](#lookups)); for `` `memo:list` `` and
  `` `memo:list:N` ``, the memos with a listed filter ([Lookups 4](#lookups)).
- **Block**: the instructions of one memo in the output.
- **Scope**: what a block applies to, as the reader is told.
- **Scope line**: the line a scope is printed on ([Layout 3](#layout)).
- **Report line**: a line of an answer that describes a malformed explicit
  attribute ([Notifications 3](#notifications)) or a problem ([Query
  terminology](#query-terminology)).

### Output requirements

Informative. Each requirement names the rules that follow from it.

1. **Attribution.** The reader can tell what each block applies to, since one
   call can return memos from several fields. ([Scope](#scope).)
2. **Context economy.** A `get` answer contains only blocks, scope lines and
   report lines or `OK`. A `list` answer contains only its lines and report
   lines or `OK`. Neither contains slugs, store names, delimiters or attributes
   the reader can't act on. ([Layout 4](#layout), [Scope 1](#scope), [Reports
   4](#reports), [Listings](#listings).)
3. **Determinism.** The same call over the same stores in the same store order
   prints the same bytes. ([Order](#order).)
4. **Document shape.** Blocks that share a scope are grouped under one scope
   line. The scopes form a tree of broader and narrower ones. Unless pragmas
   order them otherwise, the output is ordered by that tree, the way subsections
   follow their section. Apart from that, memos are printed in store order
   ([Memo order](#memo-order)). The output then has the shape of a document.
   ([Order 2 and 3](#order).)
5. **Degradation.** A malformed attribute, or a problem in one memo or store,
   never empties the answer: the implementation omits what is malformed, broken
   or can't be transmitted, reports it, and answers with the rest.
   ([Notifications 3](#notifications), [Store problems](#store-problems),
   [Reports](#reports), [Transport](#transport).)

### Scope

A scope informs the reader of what a block applies to.

1. The scope of a memo is built from its filters that cover the notification of
   the call. Each becomes a **clause**: the constraints of the filter, written
   as in the filter, without those on attribute names whose attributes in the
   notification are all injected and each come from a static value or from an
   injector that lists the attribute name in an unscoped line ([Value
   sources](#value-sources)). A relative `path` value in a clause is written as
   the path it leads to ([`path`](#path)).
2. A scope is **narrower** than another, and the other **broader**, when it
   applies only where the other applies too. The formal name is
   subsumption.[^subsumption] The words narrower and broader are those of a
   thesaurus.[^skos] Narrower is checked on the constraints, not on what they
   match. First, each `=` set constraint `NAME={A,B}` is expanded into one
   clause per member. Then the check finds a scope narrower than another when
   each of its clauses has all the constraints of some clause of the other. Two
   constraints are the same when they have the same attribute name and the same
   operator, and their values read the same ([Filters](#filters)).
   `activity=coding language=go` is narrower than `activity=coding`,
   `topic=memos` than `topic={memos,nix}`, and every scope than `general`.
3. Two scopes are the same when each is narrower than the other.
4. A clause is dropped when, taken as a scope of its own, it is narrower than
   another clause of the same scope. When two clauses are each narrower than the
   other, the clause of the later filter is dropped.
5. A scope with one empty clause is written `general`. Otherwise its clauses are
   joined by ` | `, in the order of the filters of the memo ([Pragmas
   1](#pragmas)). The constraints in each clause are joined by a space, as in a
   filter.
6. Within a clause, constraints that more blocks of the answer share are ordered
   first. Constraints that equally many blocks share keep their order in the
   filter.

### Order

The memos in the result are ordered as follows.

1. When a memo is ordered before another ([Pragmas 2](#pragmas)) and both are in
   the result, the memo is printed before the other.
2. The scopes in the answer form a tree. `general` is the root. The place of a
   scope in store order is that of its earliest memo ([Memo
   order](#memo-order)). The candidate parents of a scope are the other scopes
   in the answer that it is narrower than ([Scope 2](#scope)). Its parent is a
   candidate that no other candidate is narrower than. When several candidates
   qualify, the parent is the one earliest in store order. Siblings are ordered
   by store order. The tree is read in
   [pre-order](https://en.wikipedia.org/wiki/Tree_traversal#Pre-order,_NLR): a
   scope, then everything below it, then its next sibling.
3. A block **waits on** another block that is ordered before it and not yet
   printed. A block is **available** when it waits on no block. The **current
   scope** is the scope of the block printed last. Before the first block there
   is no current scope. The next block is the earliest available block, in store
   order, of the current scope. When the current scope has none, the next block
   is the earliest available block of the first scope in pre-order that has an
   available block and no block that waits on a block of another scope. When no
   scope qualifies, it is the earliest available block of the first scope in
   pre-order that has an available block.

### Order procedure

Informative. The procedure below is one way to compute [Order](#order) 1 to 3.
`memos` are the memos of the stores, without absent ones ([Absent
memos](#absent-memos)) and omitted ones ([Store problems](#store-problems)). The
scope rank of a block is the place of its scope in the pre-order of [Order
2](#order). The store rank of a block is the place of its memo in store order.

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

Every component in `cycles` is a `cycle` problem. `before` is the ordering of
[Order 1](#order). `comp` drops the ordering among the memos of a cycle.
Reachability extends the ordering through memos outside the result.

### Layout

Every line an answer prints ends in a line feed (0x0A).

1. A `get` answer starts as [Reports 4](#reports) specifies. The blocks of the
   result follow in order. One empty line separates each block from the next.
2. A block is the instructions of the memo ([Instructions](#instructions)) with
   each line ending ([Store terminology](#store-terminology)) replaced by a line
   feed, then leading and trailing blank lines ([Store
   terminology](#store-terminology)) removed, then a final line feed removed.
3. Right before the first block, and right before every block whose scope isn't
   the same ([Scope 3](#scope)) as the scope of the previous block, a scope line
   is printed: `SCOPE: ` followed by the scope of that block as [Scope 5 and
   6](#scope) write it.
4. Nothing else is printed in a `get` answer: no slug, store name or delimiter.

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

`MALFORMED:` report lines are about the call, which the caller can fix.
`BROKEN:` report lines are about anything else, which the user has to fix.

1. An answer has one report line, `MALFORMED: REASON: ATTRIBUTE`, per written
   attribute of a malformed explicit attribute ([Notifications
   3](#notifications)). Written attributes with the same bytes are counted once,
   however often they are passed. ATTRIBUTE is the written attribute
   ([Notifications](#notifications)) as the call passed it, escapes included,
   except for line feeds (4). The implementation defines how ATTRIBUTE shows a
   byte the transport of the answer can't transmit ([Transport](#transport)).
2. REASON is the first of these that applies:
   - `transport`: the attribute contains a byte the transport of the call can't
     transmit ([Notifications](#notifications));
   - `syntax`: it doesn't match the `wattr` rule
     ([Notifications](#notifications));
   - `type TYPE`: its value doesn't fit the type of its attribute name, TYPE
     ([Types](#types)).
3. The answer to a call has a report line, `BROKEN: PROBLEM: DETAIL`, for every
   problem ([Query terminology](#query-terminology)) present in the call.
   PROBLEM is the name of the problem. DETAIL is printed last and names where
   the problem is. The implementation defines the form of DETAIL, beyond what
   the definition of the problem requires it to name.
4. Report lines are always printed first, before any scope line: `MALFORMED:`
   lines in the order their written attributes were first passed, then `BROKEN:`
   lines in byte order. `BROKEN:` lines are compared as printed, without the
   line feed that ends them. An answer with no report lines starts with the line
   `OK` instead. One empty line follows the report lines, or `OK`, when blocks
   or listing lines follow. A line feed in the ATTRIBUTE or DETAIL of a report
   line is printed as `\n`, so every report line is one line.

```
MALFORMED: syntax: topic==memos
MALFORMED: type full-date: date=2026-10-16T12:00:00Z
BROKEN: import: github.com/example/notes/go.memo imports github.com/example/team/conventions.memo

SCOPE: general
Answer in English.
```

### Listings

A `list` answer ([Lookups 3 to 5](#lookups)) prints a line for each attribute
name or attribute, followed by a comment when it has a tag or documentation (4).
Only the listed filters of the memos in the result count.

1. `` `memo:list` `` prints each attribute name on a line of its own.
2. `` `memo:list:N` `` prints the line of N as `` `memo:list` `` would, even
   when `` `memo:list` `` doesn't list N. Then it prints one line per value the
   listed filters name for N, as an attribute: `N=VALUE`. Values that read the
   same ([Filters](#filters)) are one value, printed on one line. VALUE is the
   value as read. Every reserved byte ([Filters](#filters)) in it that is
   literal is escaped, at any position. A backtick is escaped too ([Lookups
   1](#lookups)), and so is `#` (4). Nothing else is escaped. When N is omitted
   ([Store problems](#store-problems), `unknown-type`), the answer has only its
   report lines, or `OK`.
3. Lines are ordered by the first listed filter that names them: by the store
   order of its memo ([Memo order](#memo-order)), then by its place among the
   filters of that memo ([Pragmas 1](#pragmas)). Lines first named by the same
   filter are ordered by its constraints, then by the order of the members of a
   set.
4. A comment starts with exactly ` # ` after the line, with no alignment across
   lines. It may open with **tags**: `KEY=VALUE` pairs in brackets, separated by
   spaces (`[KEY=VALUE ...]`). The line of an attribute name has the tag
   `type=TYPE` when its type isn't `string` (TYPE as in [Types](#types)). The
   line of an attribute has the tag `matching=glob` when its value is a glob. A
   space follows the brackets when documentation follows. The rest of the
   comment is documentation. Documentation that starts with `[` or `\` is
   printed with a `\` before it.
5. An attribute name is listed with its documentation. An attribute is listed
   with the documentation of its value. Both are the documentation that remains
   after merging stores ([Merging stores](#merging-stores)). The documentation
   of a value applies to every value that reads the same ([Filters](#filters)).
   The documentation of an attribute name that starts with `@`, and of its
   values, is listed only through an extension that defines it
   ([Extensions](#extensions)). Empty documentation isn't listed.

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

The reader receives the bytes of the answer as this part specifies them. The
implementation never changes a byte so that the transport can transmit the
answer, except in a report line ([Reports 1 and 3](#reports)). It omits only
what 1 and 2 specify.

1. When the transport can't transmit a byte of the block of a memo, or of the
   scope of that memo as [Scope 5 and 6](#scope) write it, the implementation
   answers as if the memo weren't in the result.
2. When the transport can't transmit a byte of documentation in a `list` answer,
   the implementation omits that documentation. When the transport can't
   transmit a byte of an attribute name or attribute, the implementation omits
   that line and its documentation.
3. Whatever 1 and 2 omit is reported in a `BROKEN:` report line ([Reports
   3](#reports)). The implementation names the problem.

### Reading instruction

An implementation that delivers answers other than through a lookup provides the
instruction for reading them. The instruction conveys:

1. A scope line applies to the blocks below it, up to the next one.
2. `general` applies to all work.
3. Constraints are written as in query language filters: `=` for that value,
   `!=` for any other value, `{a,b}` for any of them, globs, and `<`, `<=`, `>`,
   `>=` for ordered values.
4. A space joins constraints that must all be satisfied. ` | ` joins clauses of
   which one must be satisfied.
5. Values the implementation injects, and the caller doesn't pass, appear in a
   scope, unless they are static values or their injector lists them on an
   `UNSCOPED:` line.
6. Scopes form a tree of broader and narrower ones. The output is ordered by
   that tree, like sections and subsections, except where memos set their own
   order. Apart from that, blocks follow the order of their stores, and of their
   memos within each store.
7. `MALFORMED:` lines appear only at the start of an answer. Each reports that
   the call had a malformed attribute, which was omitted. The answer may
   therefore lack memos. The reason names what to fix.
8. `BROKEN:` lines appear right after those. Each reports that the setup has a
   problem the user needs to fix. The answer may lack instructions because of
   it.
9. `OK` as the first line signals that there is nothing to report.
10. In a `list` answer, ` # ` starts the comment of a line: tags in brackets,
    then documentation. A leading `\` is not part of the documentation. A line
    marked `matching=glob` represents any value it matches.
    Every other line, without its comment, can be copied unchanged into a
    lookup. An attribute name without a `type=` has the type `string`.

## Versions

This specification has a version, `MAJOR.MINOR`: two decimal numbers without
leading zeros. Corrections to the text that change no meaning don't change the
version number.

Within a major version, a new minor version may widen what is valid. It may also
make invalid what had no single meaning under the version before it. What was
valid keeps its meaning. Any other change needs a new major version.

Two versions give the same meaning to:

- a filter, when the notifications it covers and the notifications it overlaps
  are the same;
- a notification, when it reads as the same attributes, with the same ones
  malformed;
- a lookup, when it has the same answer over the same memos;
- a store, when it contains the same memos with the same properties and has the
  same problems;
- an answer, when instructions written for the older version stay correct.

An encoding defines the same meaning for what it specifies.

1. An implementation supports one or more versions. It rejects a store whose
   version it doesn't support ([Store problems](#store-problems), `version`).
2. An implementation reads a store, its filters included, at the version of the
   store. It reads notifications and lookups, and prints answers, at the newest
   version it supports. An answer contains no version. The implementation
   defines how it reads a lookup written for an older version. The
   implementation defines how a filter is checked against a notification read at
   another version.

[^siena]: A. Carzaniga, D. S. Rosenblum, A. L. Wolf, "Design and Evaluation of a
    Wide-Area Event Notification Service", *ACM Transactions on Computer
    Systems* 19(3), 2001, sections 3.1-3.4.
    <https://www.cs.cornell.edu/people/egs/cs6460-spring10/siena-tocs.pdf>

[^dey]: The literature calls this context: "any information that can be used to
    characterize the situation of an entity" (A. K. Dey, "Understanding and
    Using Context", *Personal and Ubiquitous Computing* 5(1), 2001), as in
    context-aware recommender systems (G. Adomavicius, A. Tuzhilin,
    "Context-Aware Recommender Systems", *Recommender Systems Handbook*,
    Springer, 2011). This spec uses the word situation, since context here
    denotes the context window of the model. Ranganathan's Space and Time facets
    are the place and time of the subject, not of the reader.

[^ranganathan]: S. R. Ranganathan, *Prolegomena to Library Classification* (3rd
    ed., 1967).

[^raghavan]: K. S. Raghavan, "Facet, Facet Analysis and Facet-Analytic Theory",
    *Annals of Library and Information Studies*, 2024: the terms have no
    universally accepted standard use.
    <https://or.niscpr.res.in/index.php/ALIS/article/view/8995>

[^isko]: ISKO Encyclopedia of Knowledge Organization, "Facet analysis", quoting
    B. C. Vickery: facet analysis sorts the terms of a field into homogeneous,
    mutually exclusive facets. <https://isko.org/cyclo/facet_analysis>

[^subsumption]: As in description logics, where concept C is subsumed by D when
    every instance of C is an instance of D.
    <https://en.wikipedia.org/wiki/Description_logic>

[^skos]: Broader and narrower as in thesauri and SKOS: W3C, "SKOS Simple
    Knowledge Organization System Reference", Recommendation, 18 August 2009,
    section 8, Semantic Relations. <https://www.w3.org/TR/skos-reference/#L1930>
