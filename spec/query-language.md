# memo query language

Version: query 1.0. Status: draft. This spec is normative: an implementation that disagrees
with it is wrong. A rule is stated in the indicative. The word "may"
grants a permission. Text labelled Informative or Suggested states no
requirement.

## Model

An implementation matches memos to a session the way content-based
filtering in the Siena event notification service does.[^siena] Each
memo has filters. A memo applies to a call when any of its filters
matches the call's notification. The terms facet and focus are
borrowed from [faceted classification](https://en.wikipedia.org/wiki/Faceted_classification).[^ranganathan]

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
  satisfies it ([Matching](#matching)).
- **Overlaps**: a filter overlaps a notification when it covers some
  completion of it: the notification with attributes added for any
  attribute names it lacks ([Overlaps](#overlaps)).
- **Lookup**: a request written in an instruction, of two kinds
  ([Lookups](#lookups)): listing possible attribute names or values, and
  requesting the memos that cover a notification.
- **Alternatives**: things of which one is enough: the values of an `=`
  set constraint, a memo's filters, or a notification's attributes with
  the same attribute name ([Matching](#matching)).

There are two kinds of attributes. Matching treats both kinds alike.
They differ in what they describe.

- **Classification**: what an instruction is about. The attribute name
  of a classification attribute is a **facet**, its value a **term**,
  the attribute a **focus** (plural **foci**): `topic=memos`,
  `activity=coding`. Facets are open: a store may introduce one without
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
- **Injected**: added to the notification by the implementation itself,
  without the caller naming them. Injected attributes, such as `date`
  and `time`, have values the implementation can determine on its own,
  and values describing the environment it runs in.

The query language doesn't specify how the implementation obtains
injected values.

The two distinctions are independent: the implementation may inject a
classification attribute into a notification. An explicit attribute may
be a situation, such as `path` or `hook`.

The query language doesn't specify call parameters (which stores to
search, how to order the results) or memo metadata (whether a memo is
enabled).

## Requirements

Informative. Why the language is shaped the way it is. Each requirement
names the rules that follow from it.

1. **Portability.** Instructions written for one implementation work in
   another, whatever format it stores them in. ([Lookups](#lookups),
   [Versions](#versions).)
2. **Locality.** A memo states only the conditions that are relevant to
   its instruction. ([Matching 2](#matching): attributes a filter
   doesn't constrain are ignored.)
3. **Open vocabulary.** Facets and injected attributes can be added
   without a registry. A new attribute never stops memos written before
   it from matching. ([Model](#model); [Matching 2](#matching).)
4. **Gating on demand.** A filter that constrains a facet can only cover
   notifications containing that facet. ([Matching 4](#matching).)
5. **No combinatorial writing.** Neither a memo nor a call spells out
   combinations. Alternatives within an attribute name are written as a
   set constraint. Alternatives across attribute names are written as
   separate filters. A notification lists each attribute once.
   ([Matching 1, 3 and 4](#matching).)
6. **Monotonicity.** Adding an attribute to a notification never stops a
   memo from covering it, so the outcome stays predictable as a caller
   passes more attributes. No operator tests for the absence of a value.
   ([Matching 3 and 4](#matching).) An explicit attribute that replaces
   an injected one removes an attribute as well as adding one, so this
   guarantee doesn't cover it. Overlaps is not monotone, by design: a
   notification with more attributes has fewer completions.
7. **Union.** A memo covers a notification exactly when it covers one of
   its single-valued notifications, so results for each attribute can be
   computed independently and combined. ([Matching 3](#matching).)
8. **Could apply as well as applies.** Besides whether a memo covers a
   notification, the language answers whether the memo overlaps it.
   ([Overlaps](#overlaps).)
9. **No surprises.** Dates and times are written as in RFC 3339, with
   its meaning unchanged. The notation is never ambiguous and has no
   quoting. A notification contains only concrete data.
   ([Grammar](#grammar), [Notifications](#notifications),
   [Types](#types), [Globs](#globs), [Lookups](#lookups).)
10. **Versions.** Every filter, notification and lookup is read at a
    known version, so a change to the language has a source and a target
    version. Migrating between them is therefore a job for tooling.
    ([Versions](#versions).)

## Versions

Versions are numbered as the versions spec ([versions.md](versions.md))
specifies. One version spans everything this spec defines: filters,
notifications and lookups. A store's query language version is
determined by its memo version ([versions, Memo
versions](versions.md#memo-versions)).

1. The same meaning across minor versions is:
   - for a filter, covering and overlapping the same notifications;
   - for a notification, the same attributes, with the same ones
     malformed ([Notifications 6](#notifications));
   - for a lookup, the same answer over the same stores.

   A newly reserved byte needs a new major version, since values that
   use it unescaped would change meaning.
2. A lookup in a memo's instructions is written in the query language
   version that its store's memo version names, so migrating a store
   migrates its lookups too.
3. A notification has no version. It is read at the implementation's
   version.
4. A store's filters, its definitions and the lookups in its
   instructions are read at the implementation's version too. The
   versions spec specifies whether the implementation rejects or uses
   the store ([Reading a store](versions.md#reading-a-store)). The
   implementation defines how it reads older lookups (rewriting them,
   supporting a single major version).

## Grammar

In [ABNF](https://www.rfc-editor.org/rfc/rfc5234). Its terminal values
are bytes, the encoding that RFC 5234 section 2.4 delegates to the
specification using it. `%s"..."` strings are case-sensitive
([RFC 7405](https://www.rfc-editor.org/rfc/rfc7405)):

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

- Notation is never ambiguous: a byte is escaped wherever it would
  otherwise be read with its meaning. The same rule applies to new
  operators and special bytes.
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
  attribute name, and must be one of the six: `a<>b` is an error
  (unknown operator `<>`). A value that starts with one of those bytes
  escapes it (`a<\=b`). After its first byte, a value may contain them.
- In a value, a backslash makes the next byte literal. That byte may
  be any byte but a line feed. There is no quoting.
- Reading a value removes its escapes. Each remaining byte is literal
  or, for an unescaped `*` or `?`, special to a glob. Two values
  **read the same** when, after reading, their bytes are the same and
  the same bytes are special to a glob in both: `rel\ease` and `release`
  read the same, `rel\ease*` and `release*` too, `a\*` and `a*` don't.
  When one of two values is a set and the other isn't, the other reads
  as a set whose only member is that value. Two sets read the same
  when every member of each reads the same as a member of the other:
  `{a}`, `{a,a}` and `a` read the same.
- Braces only ever form a set, and only as the whole value. A brace
  anywhere else must be escaped. A set may have any number of members.
  An `=` constraint whose set has no members can't be satisfied:
  `NAME={}`.
- Unescaped `*` and `?` form a glob ([Globs](#globs)). An unescaped glob
  byte where globs aren't allowed ([Globs](#globs)) is an error.
- The query language doesn't specify how a memo's filters are stored.
- Every byte with a meaning is ASCII. Bytes from 0x80 up have no
  meaning: the query language requires no encoding.
- The grammar reads every value as bytes. The type of a value
  determines how it is interpreted (as a glob, a date).

## Notifications

A call passes a notification in its **written form**, which the
implementation reads. In ABNF over bytes, as in [Grammar](#grammar):

```abnf
written    = wattr *( 1*WSP wattr )
wattr      = name "=" wfirst *( wchar / escape )
wfirst     = namechar / escape
wchar      = %x00-08 / %x0B-1F / %x21-29 / %x2B / %x2D-3E / %x40-5A
           / %x5E-5F / %x61-7A / %x7C / %x7E-FF
           ; any byte but HTAB LF SP * , ? [ \ ] ` { }
```

A written notification is a filter of `=` constraints only: the same
separators and escapes, no set constraints, no globs and no unescaped
backtick ([Lookups 1](#lookups)). Its **written attributes** are its
longest runs of bytes without an unescaped space or tab. Reading a
written attribute removes its escapes and yields an attribute: the
attribute name and the value's bytes. Lookups and listing lines
([output, Listings](output.md#listings)) use the same form, so an agent
copies an attribute unchanged from one to another, or into a call.

Each transport defines how a call passes the written notification.
A written attribute that contains a byte the transport can't transmit
is malformed (6). The transport passes it on as malformed instead of
dropping it silently.

1. A notification is data, never a query. Its values are concrete:
   once read, they have no escapes, no sets and no globs. A value may
   start with any byte.
2. The attribute name and operator are read as in a filter
   ([Grammar](#grammar)). In a notification, the operator is `=`.
3. A notification is a set: an attribute listed twice counts once.
   Several attributes with the same attribute name make several
   single-valued notifications ([Matching 3](#matching)): `topic=a
   topic=b`.
4. An explicit attribute replaces every injected attribute with the same
   attribute name, so a caller can override what the implementation
   would inject.
5. A path value that doesn't have the path type's form ([Types](#types))
   is malformed (6). In a path value of that form, a leading `~` is
   expanded ([Types](#types)).
6. An attribute is **malformed** when its written attribute doesn't
   match `wattr` (`topic==a`, `topic!=a`, `topic=`), its value doesn't
   fit the type of its attribute name, or its written attribute contains
   a byte the transport can't transmit. The implementation doesn't
   repair a malformed attribute.
   - A malformed explicit attribute is omitted. The implementation
     reports it. A malformed explicit attribute whose attribute name can
     be read still replaces the injected attributes with that attribute
     name. By monotonicity ([Requirements 6](#requirements)), the memos
     that cover the notification are then a subset of those that cover
     the correct one.
   - A malformed injected attribute is omitted, for covers and overlaps
     alike. Whether or not an explicit attribute replaces it (4), the
     malformed injected attribute is reported as the problem
     `injected`. The problem's detail is the attribute.

   The query language doesn't specify how the report reaches the caller.

## Types

Values are typed: strings, paths, booleans, and the date and time types
`full-date`, `partial-time` and `date-time`.

A type belongs to an attribute name, never to a single value or
constraint, so nothing in a filter or a notification spells it out. The
implementation defines which attribute names have which type. An
attribute name without a declared type has the type string. A value in a
filter that doesn't fit the type of its attribute name is an error. In a
set, each member is checked separately. For a notification, see
[Notifications](#notifications).

A path value is absolute: it starts with `/`, or is `~` or starts
with `~/`. It has no trailing `/` (except `/` itself) and no empty,
`.` or `..` elements. Symlinks aren't resolved. A filter's path value
that breaks this form is an error. Glob bytes count as ordinary
bytes for this check: `~/src/**` has the form, `src/*` doesn't.

A leading `~` denotes the home directory of the environment the
implementation runs in. Before matching, the implementation replaces it
with that directory, in a filter's path value as read
([Grammar](#grammar)) and in a notification's path value alike: `~/src`
becomes `/home/u/src`, and `~` becomes `/home/u`. The home directory is
used as found, with every trailing `/` removed. A call with a path value
starting with `~` has the problem `home` when the implementation can't
determine the home directory. The call also has the problem `home` when
the home directory, with every trailing `/` removed, doesn't have the
path type's form or doesn't start with `/`. In that call, a filter with
a path value starting with `~` covers no notification. A notification's
path value starting with `~` doesn't fit the path type ([Notifications
6](#notifications)). In values of other types, `~` is literal.

Booleans are `true` and `false`.

The date and time types are written as the rules of the same names in
[RFC 3339](https://www.rfc-editor.org/rfc/rfc3339#section-5.6), with no
extensions. RFC 3339 is a profile of
[ISO 8601](https://en.wikipedia.org/wiki/ISO_8601).
The three date and time types are ordered.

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

With `date` declared a `full-date`, a memo valid from one date until
another constrains it: `date>=2026-10-01 date<=2026-12-31`. With `time`
declared a `partial-time`, a window across midnight is two filters:

```
time>=22:00:00
time<06:00:00
```

When a constraint is checked ([Matching](#matching)), values are
compared by their type's equality, after their escapes are removed.
Strings, paths, `full-date` values and booleans are equal when their
bytes are. `partial-time` values are equal when they are the same time,
so trailing zeros in fractional seconds don't count (`22:00:00` is
`22:00:00.0`). `date-time` values are equal when they name the same
instant (`2026-10-15T07:00:00Z` is `2026-10-15T09:00:00+02:00`).

## Matching

1. A memo covers a notification when any of its filters does. A
   memo's filters are ORed. The constraints in a filter are ANDed. A
   memo is therefore a condition in
   [disjunctive normal form](https://en.wikipedia.org/wiki/Disjunctive_normal_form).
2. A filter covers a notification when the notification satisfies every
   constraint in it, constraints on the same attribute name
   included.[^siena]
3. A notification with several attributes with the same attribute name
   represents the set of its **single-valued notifications**, one for
   each combination across attribute names. A filter covers the
   notification when it covers one of them. Multiple attributes with
   the same attribute name are therefore alternatives. The query
   language doesn't specify how the reader of an instruction is told
   which of them it applies to.
4. Constraints, satisfied by a single-valued notification when:
   - `NAME=VALUE`: its attribute NAME has VALUE.
   - `NAME!=VALUE`: it has an attribute NAME, and its value isn't VALUE.
   - `NAME={A,B}`: its attribute NAME has one of the set's values.
     `NAME!={A,B}`: it has an attribute NAME, and its value is none of
     them. Both are **set constraints**.
   - `NAME<VALUE`, `NAME<=VALUE`, `NAME>VALUE`, `NAME>=VALUE`, for
     ordered types: its attribute NAME compares so with VALUE. An
     ordering constraint is an error when its attribute name has an
     unordered type or its value is a set.

   A constraint is satisfied only when the notification has an
   attribute with its attribute name, whatever its operator (superset
   matching).
5. Two `=` constraints on one attribute name, neither a set constraint,
   can be satisfied together only when their values are equal by their
   type ([Types](#types)) or one of them is a glob. Suggested: such
   constraints are written as two filters or as a set constraint.
6. Values in `=`, `!=` and set constraints may be globs
   ([Globs](#globs)).

## Overlaps

1. A **completion** of a single-valued notification is the notification
   with attributes added for attribute names it has no attribute with,
   each with a value a notification can have for that attribute name.
   No attribute is added for an attribute name the notification already
   has. The notification is a completion of itself.
2. A filter overlaps a notification when it covers some completion
   of one of the notification's single-valued notifications. A memo
   overlaps a notification when any of its filters does.
3. Every filter that covers a notification overlaps it. When the
   notification has an attribute with every attribute name a filter
   constrains, the filter covers the notification exactly when it
   overlaps it.

For example, `topic=memos activity=coding` overlaps `topic=memos`, and
`topic=memos activity={}` doesn't: no value of `activity` is in an empty
set.

Informative. A shortcut computes whether a filter overlaps a
notification: it drops every constraint on an attribute name the
notification has no attribute with, and checks whether the remaining
constraints cover the notification. The shortcut is wrong for filters
whose constraints on a missing attribute name can't be satisfied
together (`activity={}`, or `date>2026-12-01 date<2026-11-01`): it
accepts them, where the definition rejects them. For every filter that can
be satisfied the two agree.

Informative. The idea is borrowed from databases with incomplete
information.[^certain] A notification represents all its completions,
as an incomplete database represents the complete ones. Covers is the
certain answer, true in every completion. Overlaps is the possible
answer, true in at least one. Siena calls the same shape relevance: two
sets of notifications that intersect.[^siena]

## Globs

Globs replace Siena's string operators: `a*` is prefix, `*a`
suffix, `*a*` substring and `*` any.[^siena]

- A glob always matches the whole value: `go*` doesn't match `ago`, and
  `foo` doesn't match `~/x/foo`.
- In a string, `*` matches any sequence of bytes, the empty one
  included, and `?` matches one byte.
- In a path, `*` and `?` match as in a string but never match `/`. A
  trailing `/**` matches the directory itself (`/` for `/**`) and
  everything inside it, at any depth. `/**/` matches zero or more
  directories. Any other `**` is two `*`. A leading `.` is matched like
  any other byte.
- Globs aren't allowed in `full-date`, `partial-time`, `date-time` and
  boolean values.
- Globs aren't allowed in ordering constraints.

## Lookups

A lookup is written in an instruction, which is free-form text in any
format. In ABNF over bytes, as in [Grammar](#grammar):

```abnf
lookup     = %s"`memo:" ( list / get ) "`"
list       = %s"list" [ ":" name ]
get        = %s"get:" written   ; Notifications
```

The query language doesn't specify which memos participate in a lookup.
Only text in an instruction that matches `lookup` is a lookup.

1. The backticks delimit the lookup. A backtick (0x60) inside one is
   reserved: attribute names contain none, and a value escapes it.
2. `` `memo:get:N` `` requests the memos that cover the notification N.
   N is a written notification ([Notifications](#notifications)), read
   as the notification of a call is read.
3. `` `memo:list` `` requests the attribute names a caller passes to
   find memos, each with its type: every attribute name a listed filter
   (4) constrains, except the attribute names of the call's injected
   attributes.
   `` `memo:list:N` `` requests N's type and the values listed filters
   name for N. N runs to the closing backtick, so it may contain `:`.
4. The **listed filters** are the filters that overlap the
   notification made of the call's injected attributes, so a listing
   excludes what those attributes rule out (another account, a date
   that has passed). Each filter counts on its own: with the filters
   `arch=amd64 topic=x` and `topic=y` and the injected attribute
   `arch=arm64`, `` `memo:list:topic` `` lists `y` and not `x`.
5. The values a filter names for N are the values of its
   constraints on N, whatever their operator. A set constraint
   names its members. A glob is listed as a pattern: any value it
   matches can be passed. The listed values are the ones in use, not
   the ones that match: passing `finance` stops `topic!=finance` from
   matching, as its author intended. A value that isn't listed is still
   valid.
6. An agent needs an instruction that tells it what to do with a
   lookup.
   The query language doesn't specify how the agent carries one out (a
   command, a tool call, a library call) or how the answer is printed.

## Extensions

An attribute name that starts with `@` (0x40) belongs to an extension,
which defines its type, its values and how it matches. The query
language defines none.

1. When the implementation has no extension for an `@` attribute
   name, a filter that constrains that attribute name never covers a
   notification, so the filter never overlaps one either and is never a
   listed filter.
2. A notification attribute with such an attribute name is valid.

## Deviations from the literature

1. A type belongs to an attribute name. In Siena every attribute and
   constraint has its own type. With Siena's typing, a filter would need
   the type spelled out on every constraint.
2. A focus is `NAME=VALUE`. In Ranganathan's facet analysis a focus is
   the value, one division within a facet. His foci are drawn from
   schedules that belong to one facet, so the facet is implied. Values
   here repeat across facets, so the attribute name is
   written.[^raghavan] The value alone is a term, the word the
   Classification Research Group's facet analysis uses for what is
   sorted into facets.[^isko]
3. Facets are open, so they are not collectively exhaustive.

## Conformance cases

The examples in this spec are its conformance cases, as in
[CommonMark](https://github.com/commonmark/commonmark-spec): tests of the
query language extract them from this document and run them. Every
example refers back to the rule it tests.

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

[^certain]: T. Imieliński, W. Lipski, "Incomplete Information in Relational
    Databases", *Journal of the ACM* 31(4), 1984; possible answers as in
    L. Libkin, "Incomplete Information", lecture slides, 2018.
    <https://homepages.inf.ed.ac.uk/libkin/teach/beijing2018/incinf.pdf>

[^ranganathan]: S. R. Ranganathan, *Prolegomena to Library Classification*
    (3rd ed., 1967). Not yet read. The definitions here are based on
    secondary sources.

[^raghavan]: K. S. Raghavan, "Facet, Facet Analysis and Facet-Analytic
    Theory", *Annals of Library and Information Studies*, 2024: the terms
    have no universally accepted standard use.
    <https://or.niscpr.res.in/index.php/ALIS/article/view/8995>

[^isko]: ISKO Encyclopedia of Knowledge Organization, "Facet analysis",
    quoting B. C. Vickery: facet analysis sorts the terms of a field into
    homogeneous, mutually exclusive facets.
    <https://isko.org/cyclo/facet_analysis>
