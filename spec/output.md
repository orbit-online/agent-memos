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
   nothing with. (Layout 4, Scope 1.)
3. **Determinism.** The same call over the same stores in the same
   store order prints the same bytes. (Order.)
4. **Document shape.** Instructions that share a scope sit together under
   one scope line, general ones before the specific ones that refine
   them, so the output reads like a document, and a store reads in the
   order its author wrote it. (Order 3 to 5.)
5. **Versions.** This spec has a version, so instructions written for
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
2. Memos that come before and after each other through 1, directly or
   through other memos, form a cycle. 1 sets no order among the memos
   of a cycle; their pragmas toward memos outside it still apply. A
   cycle is not an error; finding one is left to linters.
3. Among the orders 1 allows, the output has as few scope lines as
   possible (Layout 3).
4. Among those, scopes follow as an outline: `general` first, then each
   scope followed by the scopes that share most of its *constraints*,
   fewer *constraints* before more. In
   `activity=coding`, `activity=coding language=go`, `topic=memos`,
   `topic=memos activity=authoring`, each scope refines the one before
   it or starts a new branch. **Open**: the exact rule, and where scopes
   with alternatives go.
5. The order is stable over the **store order**: of the orders 1 to 4
   allow, the output takes the earliest by store order, comparing block
   by block from the first. The store order is the order the stores
   give their memos: stores in the order the call lists them (a call
   parameter, not part of this spec), and the memos of one store as
   its format orders them (file format, Memo order). It never comes
   from slugs or store names.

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
leave out part of why a memo matched. It describes the memo's domain, so
the instruction still reads right as the work moves within it.

1. A memo's scope is built from its *filters* that *cover* the call's
   *notification*. Each becomes an **alternative**: the *filter*'s
   *constraints*, written as in the *filter*, without those on *names*
   whose *attributes* in the *notification* are all *injected*. *Injected*
   *attributes* hold for the whole session; a caller that passes one
   explicitly sees it.
2. An alternative whose *constraints* include all of another
   alternative's is dropped, and so is a second copy of one, by the
   [absorption law](https://en.wikipedia.org/wiki/Absorption_law)
   (A or (A and B) is A). An empty alternative therefore leaves only
   itself.
3. A scope with one empty alternative is written `general`. Otherwise
   its alternatives are joined by ` | `, the *constraints* in each by a
   space, as in a *filter*.
4. Two scopes are the same when they have the same alternatives, each
   with the same *constraints*, in any order.
5. Within an alternative, *constraints* that more blocks of the answer
   share come first, so neighbouring scope lines start alike, then in the
   order the *filter* writes them.

`topic!=finance` reads as every topic but finance, so it stays in the
scope as written. Values keep the *filter*'s escapes, so a space in a
value is `\ `.

## Reading instruction

Informative. An implementation gives its reader an instruction for
reading answers (see the start of this spec). Whatever its wording, and however
much of it a given reader needs, it conveys:

1. A scope line applies to the blocks below it, up to the next one.
2. `general` applies to all work.
3. *Constraints* are written as in query language *filters*: `=`, `!=`
   as everything but that value, `{a,b}` as any of them, globs, and
   `<`, `<=`, `>`, `>=` for ordered values.
4. A space means all of them hold, ` | ` that one of the alternatives
   does.
5. Values the session holds throughout never appear in a scope.
6. Specific scopes follow the general ones they refine; otherwise blocks
   come in the order their stores were written.
