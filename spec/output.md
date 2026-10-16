# memo output

Version: output 1.0. Status: draft. This spec is normative: an implementation that disagrees
with it is wrong. Sections marked **Open** have no agreed text yet.

This spec says what memo prints for a reader to act on: which memos'
instructions appear, in what order, and how the reader learns what each
applies to. Which memos a call selects is the query language's
([query-language.md](query-language.md)); how memos are stored is the
file format's ([file-format.md](file-format.md)). Words set in italics
carry the meaning those specs give them.

It covers what the answer to a *lookup* (`` `memo:get:…` `` or
`` `memo:list…` ``) contains and how it reads: everything a store's
instructions could tell a reader about it, since stores are portable
between implementations. How a *lookup* is carried out and how its
answer reaches the reader are the implementation's (query language,
Lookups 6), and so are flags, diagnostics outside the answer, other
commands, and files that deliver answers ahead of time to a reader that
can't carry out a *lookup*. An implementation that delivers answers
some other way also provides the instruction for reading them.

## Model

- **Reader**: whoever acts on the output, an agent or a person.
- **Result**: the memos a *lookup* returns: for `` `memo:get:N` ``, the
  memos that *cover* N; for `` `memo:list…` ``, the *listed filters*
  (query language, Lookups). A memo with `state=disabled` (file format,
  `pragmas`) is never in a result.
- **Block**: one memo's instructions in the output.
- **Scope**: what a block applies to, as the reader is told.
- **Scope line**: the line that states a scope.
- **Run**: adjacent blocks with the same scope.

## Requirements

1. **Attribution.** The reader can tell what each instruction applies to,
   since one call can return memos from several fields. (Scope.)
2. **Context economy.** The output carries instructions and scope lines
   only: no memo names, stores, markers or *attributes* the reader can do
   nothing with. (Layout 4, Scope 2.)
3. **Determinism.** The same call over the same stores prints the same
   bytes, on every platform. (Order 3, Layout.)
4. **Versions.** This spec has a version, so instructions written for
   one version of the output can be migrated to another, or rejected
   when they can't. (Version.)

## Version

A version is `MAJOR.MINOR`, numbered as the file format's are (file
format, Versions). Output never prints it: a reader can't act on one.

1. Within a major version, a new minor version only changes output in
   ways that instructions written for an older minor still read
   correctly. Anything else needs a new major version.
2. Instructions that tell a reader how to read output depend on the
   version they were written for, so a store states the oldest output
   version its instructions were written for (file format, `output`). An
   implementation that doesn't print that major version, or prints only
   an older minor version, rejects the store.
3. An answer is printed at one version, the implementation's own.

## Order

The result's memos are ordered as follows.

1. A memo with `after=X` comes after the memo X refers to, and a memo
   with `before=X` before it, when both are in the result (file format,
   `pragmas` and Memo references). A *memo reference* to a memo not in
   the result orders nothing.
2. Memos left unordered by 1 are ordered by the call's sort keys, then by
   slug, then by store name, comparing bytes. **Open**: sort keys, a call
   parameter not specified anywhere, possibly dropped.
3. The order is a topological sort in which, each time several memos have
   all their predecessors placed, the smallest by 2 comes next.
4. **Open**: a cycle among the result's `before=`/`after=` pragmas. Today
   it is an error.

A memo is identified by its store and its slug, so two memos with one
slug in different stores are both in the result.

## Layout

1. The output is the result's blocks in order, separated by one empty
   line, ending in a line break. An empty result prints nothing.
2. A block is the memo's `instructions` section as the file format reads
   it (leading and trailing blank lines trimmed). A memo whose
   instructions are empty prints no block and no scope line.
3. A scope line, `SCOPE: ` followed by the scope, comes before the first
   block and before every block whose scope differs from the previous
   block's.
4. Nothing else is printed: no memo slug, store, path or delimiter.

```
SCOPE: activity=coding language=go
Wrap errors with fmt.Errorf("...: %w", err).

Start error messages lower-case.

SCOPE: general
Answer in English.
```

An instruction with a line starting `SCOPE: ` reads as a scope line.
This spec doesn't prevent it.

**Open**: how a `get` answer reports a malformed *attribute* it left out (query
language, Notifications 6) and what the report tells the reader to do,
such as call again with the *attribute* fixed. Layout 4 allows nothing
but blocks and scope lines today.

**Open**: how a `list` answer (query language, Lookups) is printed: how a
glob is marked as a pattern, and how types are shown (leaving out
`string`, the default, would save context).

## Scope

The scope exists only to give the reader the right context for an
instruction. One algorithm without special cases produces it, and it may
leave out part of why a memo matched.

1. In a `get` answer, the scope is the call's *explicit* *attributes* that
   the memo matched, in the order the call gave them, separated by spaces.
   It is `general` when there are none.
2. *Injected* *attributes* never appear in a scope; they hold for the whole
   session. A caller that passes one explicitly sees it.

**Open**: the scope under the query language's *filters*, set
*constraints* and `!=`:

1. Which *filter* the scope comes from when several *cover* the
   *notification*, and whether *filters* covering through different
   *attributes* get separate scopes (two *filters* `topic=memos` and
   `activity=authoring` merged into one line read as "only when both").
2. Whether a *filter*'s `!=` *constraints* on the shown *names* appear
   (`topic=a topic!=finance`).
