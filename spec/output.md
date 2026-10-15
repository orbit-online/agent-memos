# memo output

Status: draft. This spec is normative: an implementation that disagrees
with it is wrong. Sections marked **Open** have no agreed text yet.

This spec says what memo prints for a reader to act on: which memos'
instructions appear, in what order, and how the reader learns what each
applies to. Which memos a call selects is the query language's
([query-language.md](query-language.md)); how memos are stored is the
file format's ([file-format.md](file-format.md)). Words set in italics
carry the meaning those specs give them.

It covers the answers to the query language's *lookups*
(`` `memo:get:…` `` and `` `memo:list…` ``) and views (see Views).
**Open**: what else it covers, and what it leaves to the implementation.

## Model

- **Reader**: whoever acts on the output, an agent or a person. A reader
  may have no way to run memo and only read files (see Views).
- **Result**: the memos a *lookup* returns: for `` `memo:get:N` ``, the
  memos that *cover* N; for `` `memo:list…` ``, the *listed filters*
  (query language, Lookups). A memo with `state=disabled` (file format,
  `pragmas`) is never in a result. **Open**: the result of a view.
- **Block**: one memo's instructions in the output.
- **Scope**: what a block applies to, as the reader is told.
- **Scope line**: the line that states a scope.
- **Run**: adjacent blocks with the same scope.

## Requirements

1. **Attribution.** The reader can tell what each instruction applies to,
   since one call can return memos from several fields. (Scope.)
2. **Context economy.** The output carries instructions and scope lines
   only: no memo names, stores, markers or *attributes* the reader can do
   nothing with. (Layout 4, Scope 3.)
3. **Determinism.** The same call over the same stores prints the same
   bytes, on every platform. (Order 3, Layout.)
4. **Readers without memo.** A reader that can't run memo can rebuild what
   a call would print from files written ahead of time. (Views.)
5. **Versions.** Output has a version, so an implementation that meets
   output of an older version can migrate it, or fail when it can't.
   (Version.)

## Version

Output has a version. **Open**: how it is numbered, and how the reader
learns it. Instructions that tell a reader how to read output depend on
its version, so a store may need to state the output version it was
written for, as it states `format` and `query` (file format, Versions).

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
2. In a view, the scope is the memo's own *constraints* on *names* the
   build's call has no *attribute* of, or `general` when there are none.
3. *Injected* *attributes* never appear in a scope; they hold for the whole
   session. A caller that passes one explicitly sees it.

**Open**: the scope under the query language's *filters*, set
*constraints* and `!=`:

1. Which *filter* the scope comes from when several *cover* the
   *notification*, and whether *filters* covering through different
   *attributes* get separate scopes (two *filters* `topic=memos` and
   `activity=authoring` merged into one line read as "only when both").
2. Whether a *filter*'s `!=` *constraints* on the shown *names* appear
   (`topic=a topic!=finance`).
3. How a view's scope writes set *constraints*, globs and ordering
   *constraints*.

## Views

A view is a file holding the output a reader without memo needs for one
*focus*. `build` writes views for a target: its call is the target's
*notification*, which fixes the *names* known ahead of time, and the result
is the memos that call returns.

1. For each `NAME=VALUE` that a result memo's `=` *constraint* names on a
   *name* the call has no *attribute* of, `OUT/NAME=VALUE.md` holds the
   memos naming it, laid out as in Layout, scoped as in Scope 2.
2. Memos naming no such *name* go to `OUT/general.md`.
3. For each such NAME, `OUT/list/NAME.md` holds the answer to `` `memo:list:NAME` ``.

Where it would run a call, the reader reads the file for each *focus* its
call names, plus `general.md`, and keeps the runs whose scope it meets.

**Open**:

1. A memo naming several *foci* is in several views, and a view doesn't
   say which memo a block is, so the reader can't drop the duplicates.
2. File names for values containing `/` (paths, repos), globs, set
   *constraints*, `!=` and ordering *constraints*.
3. Whether `general.md` is always written.
