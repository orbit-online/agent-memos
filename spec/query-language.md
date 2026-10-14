# memo query language

Status: draft. Normative once the open items are settled. Sections marked
**Open** have no agreed text yet.

## Model

memo applies faceted classification (Ranganathan; Wikipedia,
[Faceted classification](https://en.wikipedia.org/wiki/Faceted_classification))
in the information-filtering direction: each memo carries a standing
condition, and a call describes the session that gets matched against it.

- **Facet**: a key naming one aspect of the work (`topic`, `activity`).
- **Focus**: a value of a facet (`topic=memos`).
- Facets are open. A store may introduce one without a registry, so they
  are not collectively exhaustive.
- `store`, `sort-key`, `state`, `hook`, `valid-after` and `valid-until` use
  the KEY=VALUE notation but are not facets. **Open**: what to call them
  and how the grammar sets them apart.

## Requirements

**Open**: draft list (locality, open facets, on-demand gating,
no combinatorial memos or calls, union, monotonicity, two relations).

## Grammar

**Open**.

## Types

Strings and dates; paths are under discussion. **Open**: where a type is
declared, and whether dates get ordering operators.

Paths: a call's `path` value under `$HOME` is written with `~` before
matching (`/home/u/src` becomes `~/src`, `/home/u` becomes `~`), since
shells expand an unquoted `path=~/...`. Other keys keep `~` literal.

## Matching

1. A call with several foci for one facet means alternatives
   (disjunction). Restricting a memo to the foci it applies to is SCOPE's
   job.
2. A memo matches only if the call names every facet the memo names
   (superset matching).
3. **Open**: `!=` (universal or existential), `!=` in calls.
4. **Open**: names and definitions for strict matching (assembly) and
   lenient matching (maintenance).

## Scope

**Open**: call side or memo side, especially with `!=`.

## Deviations from the literature

**Open**.

## Conformance cases

**Open**: whether they go here or in tests.
