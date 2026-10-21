# memo output

Version: output 1.0. Status: draft. This spec is normative: an
implementation that disagrees with it is wrong. A rule is stated in the
indicative and "may" grants a permission; text labelled Informative or
Suggested states no requirement.

This spec says what an implementation prints for a reader to act on:
which memos' instructions appear, in what order, and how the reader
learns what each applies to. The query language
([query-language.md](query-language.md)) specifies which memos a call
selects. The store model ([store-model.md](store-model.md)) specifies
what a store holds, however it is stored. Words those specs define
carry the meaning those specs give them.

It says what the answer to a lookup (`` `memo:get:N` ``,
`` `memo:list` `` or `` `memo:list:N` ``) contains and how it reads.
Stores are portable between implementations, so a store's
instructions can tell a reader only what this spec says about the
answer. The implementation defines these (query language, Lookups 6):
how a lookup is carried out, how its answer reaches the reader, flags,
diagnostics outside the answer, other commands, and files that deliver
answers ahead of time to a reader that can't carry out a lookup. An
implementation that delivers answers some other way also provides the
instruction for reading them.

## Model

- **Reader**: the agent or person that acts on the output.
- **Result**: the memos a lookup returns: for `` `memo:get:N` ``, the
  memos that cover N; for `` `memo:list` `` and `` `memo:list:N` ``, the
  memos with a listed filter (query language, Lookups). A memo absent
  from answers (store model, Absent memos) is never in a result.
- **Block**: one memo's instructions in the output.
- **Scope**: what a block applies to, as the reader is told.
- **Scope line**: the line that states a scope.

## Requirements

Informative. Each requirement names the rules that follow from it.

1. **Attribution.** The reader can tell what each block applies to,
   since one call can return memos from several fields. (Scope.)
2. **Context economy.** A `get` answer carries only blocks, scope lines
   and report lines or `OK`. A `list` answer carries only its lines and
   report lines or `OK`. Neither carries memo names, stores, markers or
   attributes the reader can't act on. (Layout 4, Scope 1, Reports 4,
   Listings.)
3. **Determinism.** The same call over the same stores in the same
   store order prints the same bytes. (Order.)
4. **Document shape.** Blocks that share a scope sit together under
   one scope line. The scopes form a tree of broader and narrower ones,
   and the output follows it the way subsections follow their section,
   unless pragmas order them otherwise. The output then reads like a
   document, with each store in the order its author wrote it. (Order 3
   to 5.)
5. **Versions.** This spec has a version, so instructions written for
   one version of the output can be migrated to another, or rejected
   when they can't. (Versions.)
6. **Degradation.** A problem in one attribute, memo or store never
   empties the answer: the implementation leaves out what is broken
   (store model, Problems) or what it can't transmit (Transport), says
   so in a report line, and answers with the rest. (Reports, Transport.)

## Versions

Versions are numbered as [versions.md](versions.md) says. Output never
prints its version: a reader can't act on one.

1. Within a major version, a new minor version changes output only in
   ways that keep instructions written for an older minor correct.
   Anything else needs a new major version.
2. A store states the oldest output version its instructions were
   written for (versions.md, What a store states and Reading a store).
3. An answer is printed at one version, the implementation's own.

## Scope

The scope gives the reader the context for a block, and can leave out
part of why a memo matched.

1. A memo's scope is built from its filters that cover the call's
   notification. Each becomes a **clause**: the filter's
   constraints, written as in the filter, without those on attribute
   names whose attributes in the notification are all injected.
2. A scope is **narrower** than another, and the other **broader**, when
   it applies only where the other applies too. The formal name is
   subsumption.[^subsumption] The words narrower and broader are a
   thesaurus's.[^skos] Narrower is checked on the constraints, not on
   what they match. First, each `=` set constraint `NAME={A,B}` is
   expanded into one clause per member. Then the check finds a scope
   narrower than another when each of its clauses has all the
   constraints of some clause of the other. Two constraints are the same
   when they have the same attribute name and the same operator, and
   their values read the same (query language, Grammar): `rel\ease` is
   `release`. Globs, `!=` and ordering constraints are only compared for
   sameness, so a scope can be narrower in meaning without the check
   finding it.
   `activity=coding language=go` is narrower than `activity=coding`,
   `topic=memos` than `topic={memos,nix}`, and every scope than
   `general`.
3. A clause narrower than another clause of the same scope
   is dropped, by the
   [absorption law](https://en.wikipedia.org/wiki/Absorption_law)
   (A or (A and B) is A). Of two that are each narrower than the other,
   the later filter's is dropped. An empty clause therefore
   leaves only itself.
4. A scope with one empty clause is written `general`. Otherwise
   its clauses are joined by ` | `, in the order of the memo's
   filters (store model, Pragmas). The constraints in each clause are
   joined by a space, as in a filter.
5. Two scopes are the same when each is narrower than the other. A
   scope line shared by blocks that spell it differently is written as
   the first of them in the output spells it.
6. Within a clause, constraints that more blocks of the answer
   share come first. Constraints that equally many blocks share keep the
   order the filter writes them. Neighbouring scope lines therefore
   start alike.

## Order

The result's memos are ordered as follows.

1. A memo with an `after` pragma X comes after the memo X refers to
   (store model, Pragmas and Memo references). A memo with a `before`
   pragma X comes before the memo X refers to. Both hold only when the
   two memos are in the result.
2. Memos that come before and after each other through 1, directly or
   through other memos, form a cycle. 1 sets no order among the memos
   of a cycle; their pragmas toward memos outside it still apply. A
   cycle is not an error.
3. Among the orders 1 allows, the output has as few scope lines as
   possible (Layout 3).
4. Of the orders 3 leaves, the output takes those closest to
   [pre-order](https://en.wikipedia.org/wiki/Tree_traversal#Pre-order,_NLR)
   over a tree of the answer's scopes: a scope, then everything below
   it, then its next sibling. An order is closer to pre-order the fewer
   pairs of blocks it has in the opposite order to pre-order. An order
   in pre-order has no such pairs. A scope's place in store order is
   that of its earliest memo. `general` is the root. Of the other
   scopes in the answer that a scope is narrower than (Scope 2), its
   parent is one that none of the others is narrower than. When several
   are, the parent is the one earliest in store order. Siblings follow
   in store order.
5. The order is stable over the store order (store model, Memo order):
   of the orders 1 to 4 allow, the output takes the earliest by store
   order, comparing block by block from the first.

A memo is identified by its store and its slug, so two memos with one
slug in different stores are both in the result.

## Layout

Every line an answer prints ends in a line feed (0x0A).

1. A `get` answer starts as Reports 4 says: its report lines, or `OK`
   when there are none. The result's blocks follow in order. One empty
   line separates each block from the next. The answer ends in a line
   feed.
2. A block is the memo's instructions (store model, Instructions) with
   each carriage return (0x0D) before a line feed removed, then leading
   and trailing blank lines removed, then a final line feed removed. A
   **blank line** is one that is empty or holds only spaces (0x20) and
   tabs (0x09).
3. A scope line, `SCOPE: ` followed by the scope, comes right before the
   first block and right before every block whose scope differs from the
   previous block's.
4. Nothing else is printed in a `get` answer: no memo slug, store, path
   or delimiter.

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

A line starting `SCOPE: ` inside a block reads as a scope line. The
block is still printed as Layout 2 says.

## Reports

Report lines say what is wrong. There are two kinds. `MALFORMED:`
lines are about the reader's own call, which the reader can fix.
`BROKEN:` lines are about anything else, which the user has to fix.

1. Each malformed explicit attribute (query language, Notifications
   6) gets one report line per written attribute, compared byte for
   byte, however often that written attribute is passed:
   `MALFORMED: REASON: ATTRIBUTE`. ATTRIBUTE is the written attribute
   (query language, Notifications) as the call carried it, escapes
   included, except for line feeds (4). The implementation defines how
   ATTRIBUTE shows a byte the answer's delivery can't transmit
   (Transport).
2. REASON is the first of these that applies:
   - `transport`: the attribute holds a byte the call's transport
     can't transmit (query language, Notifications);
   - `syntax`: it doesn't match the query language's `wattr` rule;
   - `type TYPE`: its value doesn't fit the type of its attribute
     name, TYPE.

   Types are written `string`, `path`, `full-date`, `partial-time`,
   `date-time` and `boolean`.
3. Each problem the user has to fix that is present in a call gets
   one report line, `BROKEN: PROBLEM: DETAIL`, in that call's answer,
   whether or not it left anything out of that answer. PROBLEM is the
   name the problem's definition gives it: in the store model's
   Problems, in an encoding, in the implementation or in another spec.
   DETAIL comes last and says where the problem is. The implementation
   defines the form of DETAIL, beyond what the problem's definition says
   it names.
4. Report lines always come first, before any scope line:
   `MALFORMED:` lines in the order their written attributes were first
   passed, then `BROKEN:` lines in byte order. An answer with no report
   lines starts with the line `OK` instead. One empty line follows the
   report lines, or `OK`, when blocks or listing lines follow. A line
   starting `MALFORMED: ` or `BROKEN: ` after that empty line is part of
   an instruction or a listing line. A line feed in a report line's
   ATTRIBUTE or DETAIL is printed as `\n`, so every report line is one
   line. Byte order is judged on the lines as printed, without the
   line feed that ends them.

```
MALFORMED: syntax: topic==memos
MALFORMED: type full-date: date=2026-10-16T12:00:00Z
BROKEN: import: github.com/example/notes/go.memo imports github.com/example/team/conventions.memo

SCOPE: general
Answer in English.
```

## Listings

A `list` answer (query language, Lookups 3 to 5) prints a line for each
attribute name or attribute, followed by a comment when it has a tag
or a definition (4). Only the listed filters of the result's memos
count. Report lines come first, as in a `get` answer (Reports).

1. `` `memo:list` `` prints each attribute name on a line of its own.
2. `` `memo:list:N` `` prints N's line as `` `memo:list` `` would, even
   when `` `memo:list` `` doesn't list N (N is the attribute name of one
   of the call's injected attributes, or no listed filter constrains
   it). Then it prints one line per value the listed filters name for
   N, as an attribute: `N=VALUE`. Values that read the same (query
   language, Grammar) get one line. VALUE is the value as read. Every
   reserved byte (query language, Grammar) in it that stands for itself
   is escaped, at any position, so a glob's literal `*` and `?` are
   escaped and its special ones aren't. A backtick is escaped too (query
   language, Lookups 1), and so is `#` (4). Nothing else is escaped. A
   line that isn't a glob can therefore be copied into a lookup or a
   call.
3. Lines come in store order (store model, Memo order) of the first
   listed filter that names them, the filters of one memo in their order
   (store model, Pragmas 1). Lines first named by the same filter
   follow the order of its constraints, then the order of a set's
   members.
4. An attribute name's line has the tag `type=TYPE` when its type
   isn't `string` (TYPE as in Reports 2). An attribute's line has the
   tag `matching=glob` when its value is a glob. A comment starts with
   exactly ` # ` after the line, with no alignment across lines. When
   the line has tags, the comment then has `[KEY=VALUE ...]`, the tags
   separated by spaces. A space follows the brackets when a definition
   follows. The rest of the comment is a definition. A definition that
   starts with `[` is printed with a `\` before it.
5. An attribute name's and an attribute's definitions come from every
   loaded store (store model, Definitions), in store order. The
   definitions of an attribute name that starts with `@`, and of its
   attributes, are listed only through its extension (query language,
   Extensions).
6. An attribute name or attribute with several definitions gets one per
   line. The first goes in its comment. Each other one goes on a line of
   its own below it. That line has its `#` under the first one's `#`,
   counted in bytes, and a space after the `#`.
   Byte-identical definitions are printed once.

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
                 # Text about how a tool works, once it no longer follows the tool
activity=authoring # Text that tells its reader what to do
```

```
OK

path # [type=path]
path=~/infra/clusters/prod
path=~/src/** # [matching=glob]
```

## Transport

The implementation defines how an answer reaches the reader (see the
start of this spec), but the reader gets the answer's bytes as this
spec gives them. The implementation never changes a byte to make the
answer fit the way it delivers answers, except in a report line
(Reports 1 and 3).
It leaves out only what 1 and 2 say.

1. When it can't transmit a byte of a memo's block, or of that memo's
   scope as the memo spells it (Scope 4), it answers as if the memo
   weren't in the result.
2. When it can't transmit a byte of a definition in a `list` answer, it
   leaves that definition out. When it can't transmit a byte of an
   attribute name or attribute, it leaves out that line and its
   definitions.
3. Whatever 1 and 2 leave out gets a `BROKEN:` report line (Reports 3).
   The implementation names the problem.

## Reading instruction

Informative. An implementation that delivers answers some other way
gives its reader an instruction for reading them (see the start of this
spec), in its own words and at the length a given reader needs.

The instruction builds on how the agent already reads the notation
(query language, Requirements 9).

Whatever its wording, the instruction conveys:

1. A scope line applies to the blocks below it, up to the next one.
2. `general` applies to all work.
3. Constraints are written as in query language filters: `=` for that
   value, `!=` for everything but that value, `{a,b}` for any of them,
   globs, and `<`, `<=`, `>`, `>=` for ordered values.
4. A space joins constraints that must all be satisfied. ` | ` joins
   clauses of which one must be satisfied.
5. Values the implementation injects, and the caller doesn't pass,
   never appear in a scope.
6. Scopes form a tree of broader and narrower ones, and the output
   follows it like sections and subsections. Apart from that, blocks
   come in the order their stores were written.
7. `MALFORMED:` lines come only at the start of an answer. Each reports
   that the call had a malformed attribute, which was left out. The
   answer may therefore lack memos. The reason says what to fix.
8. `BROKEN:` lines come right after those. Each reports that the setup
   has a problem the user needs to fix. The answer may lack instructions
   because of it.
9. `OK` as the first line signals that there is nothing to report.
10. In a `list` answer, ` # ` starts a line's comment: tags in
    brackets, then a definition. A `\` before a definition's leading `[`
    is not part of it. A line marked `matching=glob` stands for any
    value it matches. Every other line, without its comment, can go
    into a lookup as it stands. An attribute name without a `type=` is
    a string. Several definitions are alternatives.

[^subsumption]: As in description logics, where concept C is subsumed
    by D when every instance of C is an instance of D.
    <https://en.wikipedia.org/wiki/Description_logic>

[^skos]: Broader and narrower as in thesauri and SKOS: W3C, "SKOS Simple
    Knowledge Organization System Reference", Recommendation, 18 August
    2009, section 8, Semantic Relations.
    <https://www.w3.org/TR/skos-reference/#L1930>
