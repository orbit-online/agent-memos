# memo query language

Status: draft. This spec is normative: an implementation that disagrees
with it is wrong. Sections marked **Open** have no agreed text yet.

## Model

memo matches memos to a session the way content-based filtering does:
each memo carries a standing filter, and a description of the session is
matched against every filter.[^siena] The words below come from Siena;
facet and focus come from
[faceted classification](https://en.wikipedia.org/wiki/Faceted_classification),[^ranganathan]
which also gives the discipline for choosing facets: each facet is one
aspect of what an instruction is about, orthogonal to the others.

- **Attribute**: a name and a value, written `NAME=VALUE`.
- **Notification**: the description of the session a memo call passes, a
  set of attributes. A notification is data: every value in it is
  concrete. The query is in the filters.
- **Filter**: a set of constraints. A memo has one or more filters, one
  per line.
- **Constraint**: an attribute name, an operator and a value
  (`topic=memos`, `topic!=finance`, `date>=2026-10-01`).
- **Covers**: a filter covers a notification when it matches it (strict
  matching, used to assemble).
- **Overlaps**: a filter overlaps a notification when it covers some
  completion of it (lenient matching, used for maintenance).

Attributes come in two kinds. Matching treats them alike; they differ in
what they say.

- **Classification**: what an instruction is about. The name of a
  classification attribute is a **facet**, the attribute a **focus**
  (plural foci): `topic=memos`, `activity=coding`, `command=plan`,
  `repo=orbit-online/agent-memos`. Facets are open: a store may introduce one
  without a registry, so they are not collectively exhaustive. `topic` is
  a facet like any other; memo has no topic-based subscription in the
  publish/subscribe sense.
- **Situation**: where and when an instruction is delivered, independent
  of what it is about:[^dey] `arch`, `machine`, `environment`,
  `capability.*`, `session-phase`, `path`, `hook`, `date`, `time`. An
  instruction for a path holds for whatever is at that path (`path=/tmp`);
  an instruction for a repo goes with the repo.

Attributes also differ in who supplies them:

- **Explicit**: passed by whoever calls memo (`topic=memos`, `hook=startup`,
  `path=~/src/app`).
- **Injected**: added to the notification by memo itself, without the
  caller naming them: values memo can determine on its own, such as
  `date` and `time`, and values describing the environment it runs in.
  Siena does the same with the timestamp it adds to every
  notification.[^siena]

An explicit attribute replaces every injected attribute of the same name,
so a caller can override what memo would inject. How memo obtains
injected values is not part of the query language.

The two distinctions run parallel without lining up. In practice most
classification attributes are explicit and most situation attributes are
injected, but they answer different questions: classification or
situation is what an attribute says, explicit or injected is who supplies
it. Whether a situation attribute is explicit depends on what calls memo:
a caller passing `path` and `hook` today could leave them to an
integration that injects them. An explicit attribute can replace an
injected one of either kind, and nothing stops a source from injecting a
classification attribute it can determine, such as the repo checked out at
the session's path. Matching treats all four
combinations alike.

Call parameters (which stores to search, how to order the results) and
memo metadata (whether a memo is enabled) are not part of the query
language.

## Requirements

**Open**: draft list (locality, open facets, on-demand gating,
no combinatorial memos or calls, union, monotonicity, two relations).

## Grammar

In [ABNF](https://www.rfc-editor.org/rfc/rfc5234), over Unicode code
points:

```abnf
filter     = constraint *( 1*WSP constraint )
constraint = name operator value
name       = 1*( ALPHA / DIGIT / "_" / "." / "-" )
operator   = "!=" / "<=" / ">=" / "=" / "<" / ">"
value      = set / item
set        = "{" [ item *( "," item ) ] "}"
item       = 1*( char / escape )
char       = %x21-2B / %x2D-5B / %x5D-7A / %x7C / %x7E / %x80-10FFFF
escape     = "\" ( VCHAR / WSP )

attribute  = name "=" 1*%x20-10FFFF  ; in a notification
```

- Notation is never ambiguous: a character with a meaning is always
  escaped where it stands for itself, wherever it appears. New operators
  and special characters follow the same rule.
- The operator ends the name, so a value may contain `=`, `!`, `<` and
  `>`.
- A backslash makes the next character literal: a space, a backslash, a
  comma, a brace, or a glob character. There is no quoting.
- Braces only ever form a set, and only as the whole value; a brace
  anywhere else must be escaped. A set may have any number of members:
  `{a}` means `a`, and `{}` can't be met.
- A notification's values are concrete and taken as they are: no escapes,
  no sets, no globs. How a notification and a memo's filters are stored
  or passed is not part of the query language.
- The grammar reads every value as text; its type decides what it means
  (a glob, a date).

## Types

Values are typed: strings, paths, dates, times of day, datetimes and
booleans. An implementation may support only strings.

A type belongs to an attribute name, never to a single value or
constraint, so nothing in a filter or a notification spells it out.
Names' types are declared outside the query language (`date` as a date,
`time` as a time of day, `path` as a path); a name without a declared type
is a string. Classification attributes are strings: foci name
categories, which are
[nominal](https://en.wikipedia.org/wiki/Level_of_measurement) and need no
order. A value that doesn't fit its name's type is an error, in a filter
and in a notification.

Dates, times of day and datetimes are written as in
[RFC 3339](https://www.rfc-editor.org/rfc/rfc3339#section-5.6), with the
offset and the seconds optional. Both relaxations are
[ISO 8601](https://en.wikipedia.org/wiki/ISO_8601): a time without an
offset is local time, and leaving out the seconds is reduced
precision.[^iso8601] All three types are ordered.

| type | RFC 3339 rule | example |
|---|---|---|
| date | `full-date` | `2026-10-15` |
| time of day | `partial-time`, seconds optional, no offset | `22:00`, `22:00:30` |
| datetime | `date-time`, seconds and offset optional | `2026-10-15T09:00`, `2026-10-15T07:00:00Z`, `2026-10-15T09:00:00+02:00` |

- Omitted seconds are `:00`. Fractional seconds follow RFC 3339.
- A value without an offset is local time, in a timezone that is not part
  of the query language. Someone who never writes an offset never needs
  to know about timezones; `Z` or an offset is the escape hatch when it
  matters. A local and an offset value compare as instants, with the local
  one read in that timezone.
- Only an uppercase `T` and `Z`, and no space in place of `T`, though
  RFC 3339 allows both: a space would need escaping, and lowercase
  adds nothing.

A memo valid from one date until another constrains `date`:
`date>=2026-10-01 date<=2026-12-31`. A window across midnight is two
filters:

```
time>=22:00
time<06:00
```

Booleans are `true` and `false`.

Paths: a notification's path value under `$HOME` is written with `~` before
matching (`/home/u/src` becomes `~/src`, `/home/u` becomes `~`), since
shells expand an unquoted `path=~/...`. Values of other types keep `~`
literal.

## Matching

1. A memo covers a notification when any of its filters does. A memo's
   filters are ORed and the constraints in a filter ANDed, so a memo is a
   condition in
   [disjunctive normal form](https://en.wikipedia.org/wiki/Disjunctive_normal_form).
2. A filter covers a notification when the notification meets every
   constraint in it, constraints on the same attribute name
   included.[^siena]
3. A notification with several attributes of one name stands for the set
   of its single-valued notifications, one for each combination across
   names. A filter covers the notification when it covers one of them.
   Multiple foci are therefore alternatives; restricting a memo to the
   foci it applies to is SCOPE's job.
4. Constraints, met by a single-valued notification when:
   - `NAME=VALUE`: its attribute NAME has VALUE.
   - `NAME!=VALUE`: it has an attribute NAME, and its value isn't VALUE.
   - `NAME={A,B}` (a set constraint): its attribute NAME has one of the
     set's values. `NAME!={A,B}`: it has an attribute NAME, and its value
     is none of them.
   - `NAME<VALUE`, `NAME<=VALUE`, `NAME>VALUE`, `NAME>=VALUE`, for
     ordered types: its attribute NAME compares so with VALUE.

   A constraint on a name the notification has no attribute of is not
   met, whatever its operator (superset matching).
5. Two `=` constraints with different values on one name can't be met
   together; write them as two filters or as a set constraint.
6. A notification holds attributes with concrete values only: no `!=`, no
   set constraints and no globs. A notification describes a session; it
   never asks a question.
7. An attribute whose values would be a set the session has
   (capabilities) is modelled as one boolean situation attribute per
   member, under a common prefix (`capability.shell=false`). The source
   that knows the whole set injects each member, absent ones as `false`;
   filters never negate a set.
8. Values in `=`, `!=` and set constraints may be globs (see Globs).
9. **Open**: exact definitions of overlaps and of a completion.

## Globs

A glob is a value pattern; filters only, never notifications. It covers
Siena's string operators: `a*` is prefix, `*a` suffix, `*a*` substring and
`*` any.[^siena] A backslash makes the next character literal (`\*`).

- Strings follow
  [POSIX pattern matching](https://pubs.opengroup.org/onlinepubs/9799919799/utilities/V3_chap02.html#tag_19_14)
  (sections 2.14.1 and 2.14.2): `*` matches any string, the empty one
  included; `?` one character; `[...]` one character from a bracket
  expression.
- Paths follow
  [gitignore's pattern format](https://git-scm.com/docs/gitignore#_pattern_format)
  for `*` and `**`: `*` and `?` don't match `/`; a trailing `/**` matches
  everything inside, at any depth, but not the directory itself; `/**/`
  matches zero or more directories. A leading `.` gets no special
  treatment. Unlike gitignore, a pattern always matches the whole value:
  `foo` never matches `~/x/foo`. A directory and everything inside it is
  a set constraint of `~/x` and `~/x/**`.
- Dates, times of day, datetimes and booleans take no globs; a glob character in one
  is an error.
- Ordering constraints take no globs.

## Scope

**Open**: call side, memo side or a mix, especially with `!=`.

## Deviations from the literature

1. A type belongs to an attribute name. In Siena every attribute and
   constraint carries its own type; memo would need it spelled out on
   every constraint.
2. A focus is `KEY=VALUE`. In Ranganathan's facet analysis a focus is the
   value, one division within a facet; his foci come from schedules that
   belong to one facet, so the facet is implied. memo's values repeat
   across facets, so the name is written.[^raghavan]
3. Facets are open, so they are not collectively exhaustive.

## Conformance cases

**Open**: whether they go here or in tests.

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

[^iso8601]: ISO 8601-1:2019, *Date and time — Representations for
    information interchange*. Not read (paywalled); the two relaxations
    follow its well-documented local time and reduced-precision rules.

[^ranganathan]: S. R. Ranganathan, *Prolegomena to Library Classification*
    (3rd ed., 1967). Not yet read; definitions here follow secondary
    sources.

[^raghavan]: K. S. Raghavan, "Facet, Facet Analysis and Facet-Analytic
    Theory", *Annals of Library and Information Studies*, 2024: the terms
    have no universally accepted standard use.
    <https://or.niscpr.res.in/index.php/ALIS/article/view/8995>
