# memo query language

Status: draft. This spec is normative: an implementation that disagrees
with it is wrong. Sections marked **Open** have no agreed text yet.

## Model

memo applies
[faceted classification](https://en.wikipedia.org/wiki/Faceted_classification)[^ranganathan]
in the information-filtering direction: each memo carries a standing
condition, and a call describes the session that gets matched against it.

- **Facet**: a key naming one aspect of the work (`topic`, `activity`).
- **Focus**: a facet with one of its values, written `KEY=VALUE`
  (`topic=memos`). Plural foci.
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

Values are typed: strings, paths, dates and booleans. An implementation may support
only strings. **Open**: where a type is declared, and whether dates get
ordering operators.

Paths: a call's `path` value under `$HOME` is written with `~` before
matching (`/home/u/src` becomes `~/src`, `/home/u` becomes `~`), since
shells expand an unquoted `path=~/...`. Other keys keep `~` literal.

## Matching

1. Multiple foci in one facet mean alternatives (disjunction). Restricting
   a memo to the foci it applies to is SCOPE's job.
2. A facet whose foci would be a set the session has (capabilities) is
   modelled as one boolean facet per member, under a common prefix
   (`capability.shell=no`). The component that knows the whole set, a
   detector, states each member's absence; memos never negate a set.
3. A memo matches only if the call names every facet the memo names
   (superset matching).
4. A memo's `!=` focus fails when the call has no focus in that facet.
5. **Open**: `!=` with multiple foci
   ([universal or existential](https://en.wikipedia.org/wiki/Quantifier_(logic))),
   `!=` in calls, `=` and `!=` mixed in one facet.
6. **Open**: strict matching (assembly) and lenient matching (maintenance)
   as certain and possible answers over the call's completions.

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

[^ranganathan]: S. R. Ranganathan, *Prolegomena to Library Classification*
    (3rd ed., 1967). Not yet read; definitions here follow secondary
    sources.

[^raghavan]: K. S. Raghavan, "Facet, Facet Analysis and Facet-Analytic
    Theory", *Annals of Library and Information Studies*, 2024: the terms
    have no universally accepted standard use.
    <https://or.niscpr.res.in/index.php/ALIS/article/view/8995>
