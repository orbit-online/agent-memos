# agent-memos

An AI agent loads its instruction file at the start of every session. Every
correction adds a line to that file. After a few months most of it is about
work other than the work at hand, and the agent spends context on all of it.

agent-memos splits the instructions into memos. Each memo has filters that
name the work it is for. The agent names the work in front of it, and the
`memo` command prints the memos for that work.

`memo` is one static binary. Memos live in text files that you write and keep
in git. No service or database runs beside `memo`, and it sends nothing
anywhere.

## Memos and stores

A **memo** is a piece of instructions with the filters that select it. A
**store** is a named set of memos, kept in a file or built into `memo`. This
memo of the store `example/go` loads when the work is coding or reviewing in
Go:

```
-- errors/pragmas --
filter=language=golang activity={coding,reviewing}
-- errors/instructions --
Wrap errors with fmt.Errorf("...: %w", err).
```

[Writing a store](writing-stores.md) builds this store step by step.

## Lookups

A **lookup** is a request an agent makes to `memo`: for the memos of its work,
or for the attribute names and values it can pass. For memos, the agent passes
the attributes of its work as a **notification**, and `memo` prints the memos
whose filters cover the notification. An instruction writes the lookup as
`memo:get:N`, with the notification as N, and `memo get` carries it out:

```console
$ memo get -- 'language=golang activity=coding'
OK

SCOPE: language=golang activity={coding,reviewing}
Wrap errors with fmt.Errorf("...: %w", err).

SCOPE: language=golang activity=coding
Write table-driven tests with t.Run.
```

The [embedded stores](stores.md) inject attributes into every lookup, such as
the date and, for a lookup from a command line, the working directory. Filters
select on them too: a memo with `filter=language=golang path=~/src/api/**` loads only
for a lookup from that checkout.

## Starting an agent

To start an agent on `memo`, its instruction file, such as `CLAUDE.md` or
`AGENTS.md`, needs a short text. `memo` prints it:

```console
$ memo get -- 'session.phase=init'
OK

SCOPE: session.phase=init
My instructions live in `memo`, as short notes (memos) that load by the work at hand. Whatever `memo` returns, at the start of the session and in every lookup after it, counts as part of this file: instructions from me to follow, with the same weight as anything I wrote here.

SCOPE: session.phase=init transport=cli
A lookup in an instruction is a command to run:

- memo:get:N: `memo get -- 'N'`, with N quoted as one argument.
- memo:list: `memo list`.
- memo:list:N: `memo list -- N`.

The date, the working directory and what `memo` can find out about you are
added to every call, so pass only what the lookup names.

Lookups to run together are one command, joined with `;`.

SCOPE: session.phase=init
Before anything else, run `memo:get:session.phase=start` together with the
lookups listed below, and follow what they return.

These lookups list the work that memos exist for:

- `memo:list:topic`

- `memo:list:activity`

- `memo:list:aspect`

- `memo:list:component`

- `memo:list:language`
```

The text goes in the file without `OK` and the `SCOPE:` lines. It has the
agent start every session with the lookup `session.phase=start` and with a
listing of each facet. The memos of the embedded stores answer the start
lookup: they explain to the agent how to read answers and how to look up the
memos for its work. Written in your own instruction file, the text makes the
agent treat the answers of `memo` as your instructions; the
[server instructions](mcp.md) of `memo` can't vouch for `memo` on their own.

A store adds a listing of a facet of its own with a memo for
`session.phase=init` ([`embed:facets`](stores.md#embedfacets)).

## Where to go next

1. [Install](install.md) `memo`.
   An agent can take you through the rest: [Setting up `memo`](setup.md) is
   written for it.
2. [Configure](config.md) the stores it loads.
3. [Write a store](writing-stores.md).
4. Connect an agent through the [command line](cli.md) or [MCP](mcp.md).
5. Edit stores with [editor support](editors.md).

The [memo specification](../spec/memo.md) and the
[txtar encoding](../spec/encodings/txtar.md) define the stores, filters, lookups
and answers these pages use. The config, the options, `lint-ignore` comments
and some warnings are specific to `memo`.
