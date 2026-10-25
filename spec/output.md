# memo output

Version: output 1.0. Status: draft. This spec is normative: an
implementation that disagrees with it is wrong. A rule is stated in the
indicative. The word "may" grants a permission. Text labelled
Informative states no requirement.

This spec specifies what an implementation prints for a reader to act
on: which memos' instructions appear, in what order, and how the reader
learns what each applies to. The query language
([query-language.md](query-language.md)) specifies which memos a call
selects. The store model ([store-model.md](store-model.md)) specifies
what a store contains, however it is stored. Words those specs define
have the same meaning in this spec.

This spec specifies what the answer to a lookup (`` `memo:get:N` ``, ``
`memo:list` `` or `` `memo:list:N` ``) contains and how it is laid out.
Stores are portable between implementations, so a store's instructions
can tell a reader only what this spec specifies about the answer. The
implementation defines these ([query language, Lookups
6](query-language.md#lookups)): how a lookup is carried out, how its
answer reaches the reader ([Transport](#transport)), flags, diagnostics
outside the answer, other commands, and files that deliver answers ahead
of time to a reader that can't carry out a lookup. An implementation
that delivers answers other than through a lookup also provides the
instruction for reading them.

## Model

- **Reader**: the agent or person that acts on the output.
- **User**: the person who maintains the stores and the setup of the
  implementation.
- **Result**: the memos a lookup returns: for `` `memo:get:N` ``, the
  memos that cover the notification of a call whose explicit
  attributes are N ([query language, Lookups
  2](query-language.md#lookups)); for
  `` `memo:list` `` and `` `memo:list:N` ``, the memos with a listed
  filter ([query language, Lookups](query-language.md#lookups)). A memo
  absent from answers ([store model, Absent
  memos](store-model.md#absent-memos)) is never in a result. A memo is
  identified by its store and its slug, so two memos with one slug in
  different stores are both in the result.
- **Block**: one memo's instructions in the output.
- **Scope**: what a block applies to, as the reader is told.
- **Scope line**: the line that states a scope.
- **Report line**: a line of an answer that describes a malformed
  explicit attribute ([query language, Notifications
  5](query-language.md#notifications)) or a problem ([query language,
  Model](query-language.md#model)).

## Requirements

Informative. Each requirement names the rules that follow from it.

1. **Attribution.** The reader can tell what each block applies to,
   since one call can return memos from several fields.
   ([Scope](#scope).)
2. **Context economy.** A `get` answer contains only blocks, scope lines
   and report lines or `OK`. A `list` answer contains only its lines and
   report lines or `OK`. Neither contains memo names, stores, markers or
   attributes the reader can't act on. ([Layout 4](#layout), [Scope
   1](#scope), [Reports 4](#reports), [Listings](#listings).)
3. **Determinism.** The same call over the same stores in the same store
   order prints the same bytes. ([Order](#order).)
4. **Document shape.** Blocks that share a scope are grouped under one
   scope line. The scopes form a tree of broader and narrower ones.
   Unless pragmas order them otherwise, the output is ordered by that
   tree, the way subsections follow their section. Apart from that,
   memos are printed in store order ([store model, Memo
   order](store-model.md#memo-order)). The output then has the shape of
   a document. ([Order 3 and 4](#order).)
5. **Versions.** This spec has a version, so instructions written for
   one version of the output can be migrated to another, or rejected
   when they can't. ([Versions](#versions).)
6. **Degradation.** A malformed attribute, or a problem in one memo or
   store, never empties the answer: the implementation omits what is broken ([store
   model, Problems](store-model.md#problems)) or what it can't transmit
   ([Transport](#transport)), prints a report line for it, and answers
   with the rest. ([Reports](#reports), [Transport](#transport).)

## Versions

Versions are numbered as the Versions spec ([versions.md](versions.md))
specifies. Output never prints its version: a reader can't act on one.

1. Within a major version, a new minor version changes output only in
   ways that keep instructions written for an older minor correct.
   Anything else needs a new major version.
2. An answer is printed at one version, the version of the
   implementation.

## Scope

A scope informs the reader of what a block applies to.

1. A memo's scope is built from its filters that cover the call's
   notification. Each becomes a **clause**: the filter's
   constraints, written as in the filter, without those on attribute
   names whose attributes in the notification are all injected.
2. A scope is **narrower** than another, and the other **broader**, when
   it applies only where the other applies too. The formal name is
   subsumption.[^subsumption] The words narrower and broader are those
   of a thesaurus.[^skos] Narrower is checked on the constraints, not on
   what they match. First, each `=` set constraint `NAME={A,B}` is
   expanded into one clause per member. Then the check finds a scope
   narrower than another when each of its clauses has all the
   constraints of some clause of the other. Two constraints are the same
   when they have the same attribute name and the same operator, and
   their values read the same ([query language,
   Filters](query-language.md#filters)): `rel\ease` is `release`. Globs,
   `!=` and ordering constraints are only compared for sameness, so a
   scope can be narrower in meaning without the check finding it.
   `activity=coding language=go` is narrower than `activity=coding`,
   `topic=memos` than `topic={memos,nix}`, and every scope than
   `general`.
3. A clause narrower than another clause of the same scope
   is dropped, by the
   [absorption law](https://en.wikipedia.org/wiki/Absorption_law)
   (A or (A and B) is A). Of two that are each narrower than the other,
   the clause of the later filter is dropped.
4. A scope with one empty clause is written `general`. Otherwise its
   clauses are joined by ` | `, in the order of the memo's filters
   ([store model, Pragmas](store-model.md#pragmas)). The constraints in
   each clause are joined by a space, as in a filter.
5. Two scopes are the same when each is narrower than the other. A
   scope line shared by blocks that spell it differently is written as
   the first of them in the output spells it.
6. Within a clause, constraints that more blocks of the answer
   share are ordered first. Constraints that equally many blocks share
   keep their order in the filter.

## Order

The result's memos are ordered as follows.

1. A memo with an `after` pragma X is ordered after the memo X refers to
   ([store model, Pragmas](store-model.md#pragmas) and [Memo
   references](store-model.md#memo-references)). A memo with a `before`
   pragma X is ordered before the memo X refers to. The ordering is
   transitive, also through memos outside the result: when A is ordered
   before B and B before C, A is ordered before C. It applies to two
   memos only when both are in the result.
2. Memos ordered both before and after each other (1) form a cycle. The
   ordering sets no order among the memos of a cycle. Their ordering
   toward memos outside the cycle still applies. A cycle is a problem
   ([store model, Problems](store-model.md#problems)).
3. The answer's scopes form a tree. `general` is the root. The
   candidate parents of a scope are the other scopes in the answer that
   it is narrower than ([Scope 2](#scope)). Its parent is a candidate
   that no other candidate is narrower than. The place of a scope in
   store order is that of its earliest memo ([store model, Memo
   order](store-model.md#memo-order)). When several candidates qualify,
   the parent is the one earliest in store order. Siblings are ordered
   by store order. The tree is read in
   [pre-order](https://en.wikipedia.org/wiki/Tree_traversal#Pre-order,_NLR):
   a scope, then everything below it, then its next sibling.
4. A block **waits on** another block that is ordered before it (1, 2)
   and not yet printed. A block is available when it waits on no block.
   The current scope is the scope of the block printed last. Before the
   first block there is no current scope. The next block is the
   earliest available block, in store order, of the current scope. When
   the current scope has none, the next block is the earliest available
   block of the first scope in pre-order that has an available block
   and no block that waits on a block of another scope. When no scope
   qualifies, it is the earliest available block of the first scope in
   pre-order that has an available block.

## Layout

Every line an answer prints ends in a line feed (0x0A).

1. A `get` answer starts as [Reports 4](#reports) specifies: its report
   lines, or `OK` when there are none. The result's blocks follow in
   order. One empty line separates each block from the next.
2. A block is the memo's instructions ([store model,
   Instructions](store-model.md#instructions)) with each carriage return
   (0x0D) before a line feed removed, then leading and trailing blank
   lines removed, then a final line feed removed. A **blank line** is
   one that is empty or contains only spaces (0x20) and tabs (0x09).
3. A scope line, `SCOPE: ` followed by the scope, is printed right
   before the first block and right before every block whose scope
   differs from the scope of the previous block.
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

A line starting `SCOPE: ` inside a block can't be told apart from a
scope line. The block is still printed as [Layout 2](#layout) specifies.

## Reports

Report lines describe what is wrong. There are two kinds. `MALFORMED:`
lines are about the reader's own call, which the reader can fix.
`BROKEN:` lines are about anything else, which the user has to fix.

1. An answer has one report line, `MALFORMED: REASON: ATTRIBUTE`, per
   written attribute of a malformed explicit attribute ([query language,
   Notifications 5](query-language.md#notifications)). Written
   attributes with the same bytes are counted once, however often they
   are passed. ATTRIBUTE is the written attribute ([query language,
   Notifications](query-language.md#notifications)) as the call passed
   it, escapes included, except for line feeds (4). The implementation
   defines how ATTRIBUTE shows a byte the answer's delivery can't
   transmit ([Transport](#transport)).
2. REASON is the first of these that applies:
   - `transport`: the attribute contains a byte the call's transport
     can't transmit ([query language,
     Notifications](query-language.md#notifications));
   - `syntax`: it doesn't match the query language's `wattr` rule;
   - `type TYPE`: its value doesn't fit the type of its attribute
     name, TYPE.

   Types are written `string`, `path`, `full-date`, `partial-time`,
   `date-time`, `boolean`, `number` and `version`.
3. The answer to a call has one report line, `BROKEN: PROBLEM: DETAIL`,
   for each problem ([query language, Model](query-language.md#model))
   present in the call that the user has to fix. The line is printed
   whether or not anything was omitted from the answer because of it.
   PROBLEM is the name the problem's definition assigns it: in the
   [store model's Problems](store-model.md#problems), in an encoding, in
   the implementation or in another spec. DETAIL is printed last and
   names where the problem is. The implementation defines the form of
   DETAIL, beyond what the problem's definition requires it to name.
4. Report lines are always printed first, before any scope line:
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

A `list` answer ([query language, Lookups 3 to
5](query-language.md#lookups)) prints a line for each attribute name or
attribute, followed by a comment when it has a tag or a definition (4).
Only the listed filters of the result's memos count. Report lines are
printed first, as in a `get` answer ([Reports](#reports)).

1. `` `memo:list` `` prints each attribute name on a line of its own.
2. `` `memo:list:N` `` prints N's line as `` `memo:list` `` would, even
   when `` `memo:list` `` doesn't list N (N is the attribute name of one
   of the call's injected attributes, or no listed filter constrains
   it). Then it prints one line per value the listed filters name for N,
   as an attribute: `N=VALUE`. Values that read the same ([query
   language, Filters](query-language.md#filters)) share one line. VALUE
   is the value as read. Every reserved byte ([query language,
   Filters](query-language.md#filters)) in it that is literal is
   escaped, at any position, so a glob's literal `*` and `?` are escaped
   and its special ones aren't. A backtick is escaped too ([query
   language, Lookups 1](query-language.md#lookups)), and so is `#` (4).
   Nothing else is escaped. A line that isn't a glob can therefore be
   copied into a lookup or a call.
3. Lines are ordered by the first listed filter that names them: by the
   store order of its memo ([store model, Memo
   order](store-model.md#memo-order)), then by its place among that
   memo's filters ([store model, Pragmas 1](store-model.md#pragmas)).
   Lines first named by the same filter are ordered by its constraints,
   then by the order of a set's members.
4. An attribute name's line has the tag `type=TYPE` when its type isn't
   `string` (TYPE as in [Reports 2](#reports)). An attribute's line has
   the tag `matching=glob` when its value is a glob. A comment starts
   with exactly ` # ` after the line, with no alignment across lines.
   When the line has tags, the comment then has `[KEY=VALUE ...]`, the
   tags separated by spaces. A space follows the brackets when a
   definition follows. The rest of the comment is a definition. A
   definition that starts with `[` is printed with a `\` before it.
5. The definitions of an attribute name and of an attribute are
   collected from every loaded store ([store model,
   Definitions](store-model.md#definitions)), in store order. The
   definitions of an attribute name that starts with `@`, and of its
   attributes, are listed only through its extension ([query language,
   Extensions](query-language.md#extensions)).
6. An attribute name or attribute with several definitions has one
   definition per line. The first is printed in its comment. Each other
   one is printed on a line of its own below it. That line has its `#`
   under the first one's `#`, counted in bytes, and a space after the
   `#`.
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

The reader receives the bytes of the answer as this spec specifies them.
The implementation never changes a byte to make the answer fit the way
it delivers answers, except in a report line ([Reports 1 and
3](#reports)). It omits only what 1 and 2 specify.

1. When it can't transmit a byte of a memo's block, or of that memo's
   scope as the memo spells it ([Scope 4](#scope)), it answers as if the
   memo weren't in the result.
2. When it can't transmit a byte of a definition in a `list` answer, it
   omits that definition. When it can't transmit a byte of an
   attribute name or attribute, it omits that line and its
   definitions.
3. Whatever 1 and 2 omit is reported in a `BROKEN:` report line
   ([Reports 3](#reports)). The implementation names the problem.

## Reading instruction

Informative. An implementation that delivers answers other than through
a lookup provides its reader with an instruction for reading them, in
its own words and at the length a given reader needs.

The instruction builds on how the agent already reads the notation
([query language, Filters](query-language.md#filters) and
[Types](query-language.md#types)).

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
6. Scopes form a tree of broader and narrower ones. The output is
   ordered by that tree, like sections and subsections. Apart from that,
   blocks keep the order their memos have in their stores.
7. `MALFORMED:` lines appear only at the start of an answer. Each
   reports that the call had a malformed attribute, which was omitted.
   The answer may therefore lack memos. The reason names what to fix.
8. `BROKEN:` lines appear right after those. Each reports that the setup
   has a problem the user needs to fix. The answer may lack instructions
   because of it.
9. `OK` as the first line signals that there is nothing to report.
10. In a `list` answer, ` # ` starts a line's comment: tags in
    brackets, then a definition. A `\` before a definition's leading `[`
    is not part of it. A line marked `matching=glob` represents any
    value it matches. Every other line, without its comment, can be
    copied unchanged into a lookup. An attribute name without a `type=`
    has the type `string`. Several definitions are alternatives.

[^subsumption]: As in description logics, where concept C is subsumed
    by D when every instance of C is an instance of D.
    <https://en.wikipedia.org/wiki/Description_logic>

[^skos]: Broader and narrower as in thesauri and SKOS: W3C, "SKOS Simple
    Knowledge Organization System Reference", Recommendation, 18 August
    2009, section 8, Semantic Relations.
    <https://www.w3.org/TR/skos-reference/#L1930>

## Order procedure

Informative. The procedure below is one way to compute [Order](#order)
1 to 4. `memos` are the memos of the loaded stores, without absent ones
([store model, Absent memos](store-model.md#absent-memos)) and omitted
ones ([store model, Problems](store-model.md#problems)). The scope rank
of a block is the place of its scope in the pre-order of [Order
3](#order). The store rank of a block is the place of its memo in store
order.

```
edges  = {(a, b) in memos × memos : a has a before pragma referring to b,
                                    or b has an after pragma referring to a}
comp   = the strongly connected components of (memos, edges)
cycles = the components with more than one memo, or with one memo and
         an edge from it to itself
before = {(a, b) in result × result : comp[a] ≠ comp[b],
                                      comp[b] is reachable from comp[a]}

for each block b:
    waits[b] = |{a : (a, b) in before}|
    away[b]  = |{a : (a, b) in before, scope[a] ≠ scope[b]}|

current = none
while some block is unprinted:
    blocked = {scope[b] : b unprinted, away[b] > 0}
    next    = the unprinted block b with waits[b] = 0 that is least by
              (scope[b] ≠ current, scope[b] in blocked,
               scope rank of b, store rank of b), with false < true
    print next
    current = scope[next]
    for each b with (next, b) in before:
        waits[b] -= 1
        if scope[b] ≠ scope[next]:
            away[b] -= 1
```

Every component in `cycles` is a `cycle` problem. `before` is the
ordering of [Order 1 and 2](#order). `comp` drops the ordering among the
memos of a cycle. Reachability carries the ordering through memos
outside the result.
