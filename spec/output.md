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
2. **Context economy.** The output carries instructions, scope lines
   and report lines only: no memo names, stores, markers or *attributes* the reader can do
   nothing with. (Layout 4, Scope 1.)
3. **Determinism.** The same call over the same stores in the same
   store order prints the same bytes. (Order.)
4. **Document shape.** Instructions that share a scope sit together under
   one scope line, broader scopes before the narrower ones within them,
   so the output reads like a document, and a store reads in the
   order its author wrote it. (Order 3 to 5.)
5. **Versions.** This spec has a version, so instructions written for
   one version of the output can be migrated to another, or rejected
   when they can't. (Version.)
6. **Degradation.** A problem in one *attribute*, memo or store never
   empties the answer: memo leaves out what it can't use, says so in a
   report line, and answers with the rest. (Order 2, Reports.)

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
4. Among those, scopes follow in
   [pre-order](https://en.wikipedia.org/wiki/Tree_traversal#Pre-order,_NLR)
   over a tree of the answer's scopes: a scope, then everything below
   it, then its next sibling. `general` is the root. A scope's parent is
   the narrowest other scope in the answer that it is narrower than
   (Scope 2); of several where none is narrower than another, the one
   earliest in store order. Siblings follow in store order. A scope's
   place in store order is that of its earliest memo.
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

1. The output is the report lines (Reports), then the result's blocks
   in order, separated by one empty line, ending in a line break. An
   answer with no report lines and an empty result prints nothing.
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

## Reports

Report lines say what memo left out of an answer. There are two kinds,
for two readers: `MALFORMED:` for the reader's own *lookup*, which it
can fix, and `BROKEN:` for the setup, which the user has to fix.

A `get` answer leaves out a malformed *attribute* and reports it (query
language, Notifications 6), so the reader knows the answer may be
missing memos and can fix the *lookup*.

1. Each malformed *attribute* gets a report line,
   `MALFORMED: REASON: ATTRIBUTE`, where ATTRIBUTE is the *attribute*
   exactly as passed. It comes last, so it needs no escaping.
2. REASON is `syntax` when the *attribute* doesn't match the query
   language's `attribute` rule, or `type` and the *name*'s type (`date`,
   `time of day`, `datetime`, `boolean`, `path`) when its value doesn't
   fit that type.
3. A problem with the setup that leaves something out of the
   answer gets a report line, `BROKEN: PROBLEM: DETAIL`, in every
   answer while it lasts. PROBLEM is the name whoever defines the
   problem gives it (the file format's Problems, the implementation, or
   another spec), and DETAIL, last, says where. Identical lines are
   printed once.
4. Report lines always come first, before any scope line:
   `MALFORMED:` lines in the order the *attributes* were passed, then
   `BROKEN:` lines, then one empty line when blocks follow. A line
   starting `MALFORMED: ` or `BROKEN: ` after the first scope line is
   part of an instruction.

```
MALFORMED: syntax: topic==memos
MALFORMED: type date: date=2026-10-16T12:00:00Z
BROKEN: import: github.com/example/notes/go.memo imports github.com/example/team/conventions.memo

SCOPE: general
Answer in English.
```

## Listings

A `list` answer (query language, Lookups 3 to 5) prints one line per
*name* or *focus*, each optionally followed by a comment. Report lines
come first, as in a `get` answer (Reports).

1. `` `memo:list` `` prints each *name* on a line of its own.
2. `` `memo:list:N` `` prints N's line as `` `memo:list` `` would, then
   one line per value the *listed filters* name for N, written as a
   *focus* in *lookup* notation (`N=VALUE`, with the escapes of
   `` `memo:get:…` ``), so a line can be copied into a *lookup*. A glob
   is written as the *filter* writes it.
3. Lines come in store order (Order 5) of the first *listed filter* that
   names them.
4. A comment is ` # ` after the line. It may start with annotations,
   `[KEY=VALUE ...]`, separated by spaces: `type=TYPE` on a *name*'s
   line when its type isn't `string`, and `matching=glob` on a glob.
   The rest of the comment is a definition.
5. A *name*'s definitions come from the `facets` sections, a
   *focus*'s from the `terms` sections (file format), of every loaded
   store, in store order.
6. A *name* or *focus* with several definitions gets one per line: the
   first in its comment, the others on the lines below it, each indented
   to the first one's ` # `. Byte-identical definitions are printed
   once.

```
topic # A system, tool or kind of artifact the work is about
activity
path # [type=path] The directory the work happens in
```

```
activity
activity=writing   # Prose about concepts and ideas that stands on its own
                   # Text about how a tool works, once it no longer follows the tool
activity=authoring # Text that tells its reader what to do
```

```
path # [type=path]
path=~/infra/clusters/prod
path=~/src/** # [matching=glob]
```

## Scope

The scope exists only to give the reader the right context for an
instruction. One algorithm without special cases produces it, and it may
leave out part of why a memo matched. It is built from the memo's
*filters*, not from the call, so the instruction still reads right as
the work moves to other sessions they *cover*.

1. A memo's scope is built from its *filters* that *cover* the call's
   *notification*. Each becomes an **alternative**: the *filter*'s
   *constraints*, written as in the *filter*, without those on *names*
   whose *attributes* in the *notification* are all *injected*. *Injected*
   *attributes* hold for the whole session; a caller that passes one
   explicitly sees it.
2. A scope is **narrower** than another, and the other **broader**, when
   it applies only where the other applies too; the formal name is
   subsumption,[^subsumption] the words are a thesaurus's.[^skos] It is
   checked on the *constraints*, not on what they match: after each set
   *constraint* `NAME={A,B}` is expanded into one alternative per
   member, every alternative of the narrower scope has all the
   *constraints* of some alternative of the broader one. Two
   *constraints* are the same when their *names* and operators are and
   their values are the same value: the same bytes once escapes are
   removed, with the same ones special to a glob (`rel\ease` is
   `release`). Globs, `!=` and ordering *constraints* are only compared
   for sameness, so a scope can be narrower in meaning without the
   check finding it. `activity=coding language=go`
   is narrower than `activity=coding`, `topic=memos` than
   `topic={memos,nix}`, and every scope than `general`.
3. An alternative narrower than another alternative of the same scope
   is dropped, by the
   [absorption law](https://en.wikipedia.org/wiki/Absorption_law)
   (A or (A and B) is A). Of two that are each narrower than the other,
   the later *filter*'s is dropped. An empty alternative therefore
   leaves only itself.
4. A scope with one empty alternative is written `general`. Otherwise
   its alternatives are joined by ` | `, the *constraints* in each by a
   space, as in a *filter*.
5. Two scopes are the same when each is narrower than the other. A
   scope line shared by blocks that spell it differently is written as
   the first of them spells it.
6. Within an alternative, *constraints* that more blocks of the answer
   share come first, so neighbouring scope lines start alike, then in the
   order the *filter* writes them.

`topic!=finance` reads as every topic but finance, so it stays in the
scope as written. Values keep the *filter*'s escapes, so a space in a
value is `\ `.

## Reading instruction

Informative. An implementation gives its reader an instruction for
reading answers (see the start of this spec), in its own words and as
long as a given reader needs.

The instruction builds on how the agent already reads the notation,
rather than going against it. The notation is chosen so that an agent
reads and writes it correctly with no instruction at all: shell globs,
brace sets, `KEY=VALUE`, `#` comments, backslash escapes and plain
words.

Whatever its wording, the instruction conveys:

1. A scope line applies to the blocks below it, up to the next one.
2. `general` applies to all work.
3. *Constraints* are written as in query language *filters*: `=`, `!=`
   as everything but that value, `{a,b}` as any of them, globs, and
   `<`, `<=`, `>`, `>=` for ordered values.
4. A space means all of them hold, ` | ` that one of the alternatives
   does.
5. Values the session holds throughout never appear in a scope.
6. Narrower scopes follow the broader ones they fall within; otherwise
   blocks come in the order their stores were written.
7. `MALFORMED:` lines, only ever at the start of an answer, mean the
   *lookup* had a broken *attribute*, which was left out, so the answer
   may lack memos; the reason says what to fix.
8. `BROKEN:` lines, right after those, mean the setup has a problem the
   user needs to fix, and the answer may lack instructions because of
   it.
9. In a `list` answer, each line can go into a *lookup* as it stands,
   except a line marked `matching=glob`, which stands for any value it
   matches. A *name* without a `type=` is a string. Text after the
   annotations is a definition; several definitions are alternatives.

[^subsumption]: As in description logics, where concept C is subsumed
    by D when every instance of C is an instance of D.
    <https://en.wikipedia.org/wiki/Description_logic>

[^skos]: Broader and narrower as in thesauri and SKOS: W3C, "SKOS Simple
    Knowledge Organization System Reference", Recommendation, 18 August
    2009, section 8, Semantic Relations.
    <https://www.w3.org/TR/skos-reference/#L1930>
