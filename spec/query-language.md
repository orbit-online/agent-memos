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
aspect of the work, orthogonal to the others.

- **Notification**: the description of the session a memo call passes, a
  set of foci. A notification is data: every value in it is concrete. The
  query is in the filters.
- **Facet**: an attribute name naming one aspect of the work (`topic`,
  `activity`).
- **Focus**: an attribute, a facet with one of its values, written
  `KEY=VALUE` (`topic=memos`). Plural foci.
- **Filter**: a set of constraints. A memo has one or more filters, one
  per line.
- **Constraint**: a facet, an operator and a value (`topic=memos`,
  `topic!=finance`).
- **Covers**: a filter covers a notification when it matches it (strict
  matching, used to assemble).
- **Overlaps**: a filter overlaps a notification when it covers some
  completion of it (lenient matching, used for maintenance).
- `topic` is a facet like any other; memo has no topic-based subscription
  in the publish/subscribe sense.
- Facets are open. A store may introduce one without a registry, so they
  are not collectively exhaustive.
- **Event attribute**: an attribute describing the moment the notification
  is sent rather than an aspect of the work: `hook` (`hook=startup`) and
  `date` (today). Filters constrain event attributes like facets; they are
  not facets.
- Call parameters (which stores to search, how to order the results) and
  memo metadata (whether a memo is enabled) are not part of the query
  language.

## Requirements

**Open**: draft list (locality, open facets, on-demand gating,
no combinatorial memos or calls, union, monotonicity, two relations).

## Grammar

**Open**.

## Types

Values are typed: strings, paths, dates and booleans. An implementation may
support only strings. **Open**: where a type is declared.

Dates are `YYYY-MM-DD` and ordered. A memo valid from one date until
another constrains `date`: `date>=2026-10-01 date<=2026-12-31`.

Paths: a call's `path` value under `$HOME` is written with `~` before
matching (`/home/u/src` becomes `~/src`, `/home/u` becomes `~`), since
shells expand an unquoted `path=~/...`. Other keys keep `~` literal.

## Matching

1. A memo covers a notification when any of its filters does. A memo's
   filters are ORed and the constraints in a filter ANDed, so a memo is a
   condition in
   [disjunctive normal form](https://en.wikipedia.org/wiki/Disjunctive_normal_form).
2. A filter covers a notification when the notification meets every
   constraint in it, constraints on the same facet included.[^siena]
3. A notification with several foci in a facet stands for the set of its
   single-focus notifications, one for each combination of foci across
   facets. A filter covers the notification when it covers one of them.
   Multiple foci are therefore alternatives; restricting a memo to the
   foci it applies to is SCOPE's job.
4. Constraints, met by a single-focus notification when:
   - `KEY=VALUE`: its focus in KEY has VALUE.
   - `KEY!=VALUE`: it has a focus in KEY, and the value isn't VALUE.
   - Set constraint: its focus in KEY has one of the set's values.
     **Open**: syntax.
   - `KEY<VALUE`, `KEY<=VALUE`, `KEY>VALUE`, `KEY>=VALUE`, for ordered
     types: its focus in KEY compares so with VALUE.

   A constraint on a facet the notification has no focus in is not met,
   whatever its operator (superset matching).
5. Two `=` constraints with different values on one facet can't be met
   together; write them as two filters or as a set constraint.
6. A notification holds foci with concrete values only: no `!=`, no set
   constraints and no globs. A notification describes a session; it never
   asks a question.
7. A facet whose foci would be a set the session has (capabilities) is
   modelled as one boolean facet per member, under a common prefix
   (`capability.shell=no`). The component that knows the whole set, a
   detector, states each member's absence; filters never negate a set.
8. **Open**: glob semantics in filters.
9. **Open**: exact definitions of overlaps and of a completion.

## Scope

**Open**: call side, memo side or a mix, especially with `!=`.

## Deviations from the literature

1. A focus is `KEY=VALUE`. In Ranganathan's facet analysis a focus is the
   value, one division within a facet; his foci come from schedules that
   belong to one facet, so the facet is implied. memo's values repeat
   across facets, so the key is written.[^raghavan]
2. Facets are open, so they are not collectively exhaustive.

## Conformance cases

**Open**: whether they go here or in tests.

[^siena]: A. Carzaniga, D. S. Rosenblum, A. L. Wolf, "Design and
    Evaluation of a Wide-Area Event Notification Service", *ACM
    Transactions on Computer Systems* 19(3), 2001, sections 3.1-3.4.
    <https://www.cs.cornell.edu/people/egs/cs6460-spring10/siena-tocs.pdf>

[^ranganathan]: S. R. Ranganathan, *Prolegomena to Library Classification*
    (3rd ed., 1967). Not yet read; definitions here follow secondary
    sources.

[^raghavan]: K. S. Raghavan, "Facet, Facet Analysis and Facet-Analytic
    Theory", *Annals of Library and Information Studies*, 2024: the terms
    have no universally accepted standard use.
    <https://or.niscpr.res.in/index.php/ALIS/article/view/8995>
