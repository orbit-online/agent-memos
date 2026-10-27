# Embedded stores

`memo` ships six stores. A config names one as `embed:NAME`. Without a config
file, `memo` loads all six ([Built-in default](config.md#built-in-default)).
`memo dump embed:NAME` prints the source of one.

An embedded store is built into `memo` and can't be edited. To change one, dump
it to a file, edit the file, and name the file in the config in its place:

```console
$ memo dump embed:memos > ~/.config/agent-memos/memos.memo
```

```yaml
stores:
  - embed:core
  - embed:agent
  - embed:facets
  - embed:interface
  - memos.memo
  - embed:docs
```

## `embed:core`

The store `memo/core` injects the date, time, working directory and operating
system of every call. It types and documents these attribute names:

| Name | Type | Example |
|---|---|---|
| `date` | `full-date` | `date=2026-10-27` |
| `time` | `partial-time` | `time=14:05:09` |
| `datetime` | `date-time`, in UTC | `datetime=2026-10-27T13:05:09Z` |
| `path` | `path` | `path=/home/u/src/api` |
| `os` | `string` | `os=linux`, `os=darwin`, `os=windows`, and `os=unix` on every OS but Windows |

A call through MCP has no `path`, and neither has any call on Windows. A filter
on these names selects by time or place:

```
filter=topic=go path=~/src/api/**
filter=activity=coding date>=2026-11-01
```

## `embed:agent`

The store `memo/agent` injects the AI agent that makes the call, its model and
the transport the call comes through. It types and documents these attribute
names:

| Name | Type | Example |
|---|---|---|
| `agent` | `string` | `agent=claude-code`, `codex`, `gemini-cli`, `opencode`, `crush`, `cline`, `roo-code`, `goose` |
| `model` | `string` | `model=claude-opus-5-5`, when the agent makes it known |
| `transport` | `string` | `transport=cli` or `transport=mcp` |
| `capability.shell` | `boolean` | `capability.shell=true` for a call from a command line, and none through MCP |

The injector recognises an agent by the environment variables that the agent
sets. It finds the model only for Claude Code on Linux, from the `--model=`
option on the command line of Claude Code. The injector runs on Linux and macOS,
so on Windows the store injects nothing.

## `embed:facets`

The store `memo/facets` types and documents the two attribute names that a
caller passes to describe its work:

- `topic`: the system, tool or kind of artifact the work is about, such as
  `topic=go`.
- `activity`: the kind of work within a topic, named to fit any topic, such as
  `activity=coding`.

Its memo `facets` loads for `topic=memo`. It tells the agent to list both names
and to look up the memos for the values that fit its work.

## `embed:interface`

The store `memo/interface` tells an agent how to use `memo`. Its memos load
for `topic=memo`:

- `reading`: how to read an answer (scope lines, report lines and listings) and
  how to look up the documentation of `memo` in [`embed:docs`](#embeddocs).
- `cli`: for `transport=cli`, how to run a lookup as a `memo` command.
- `mcp`: for `transport=mcp`, how to run a lookup as an MCP tool call and how to
  edit stores with the [MCP tools](mcp.md).

```console
$ memo get -- 'topic=memo'
```

## `embed:memos`

The store `memo/memos` holds instructions for writing and maintaining memos.
It documents `topic=memos` and the activities `authoring` and `auditing`. Its
memos load for `topic=memos`:

- `writing`: rules for writing a memo, for `activity=authoring` or
  `activity=auditing`.
- `changing`: how to change existing instructions, for `activity=authoring`.
- `cleanup`: a procedure to clean up stale memos, for `activity=auditing`.

```console
$ memo get -- 'topic=memos activity=authoring'
```

## `embed:docs`

The store `memo/docs` holds this documentation and the specifications, one memo
per heading. It types and documents the attribute name `doc`. A memo loads for
`doc=PAGE/ANCHOR`: the page on this site without `.md` and `encodings/`, and
the heading's anchor. `doc=cli/memo-lint` is [`memo lint`](cli.md#memo-lint).
`doc=spec/txtar/storedocs` is [`store/docs`](spec/encodings/txtar.md#storedocs).
The instructions of each memo are the text up to the next heading. The values
of `doc` are the table of contents:

```console
$ memo list -- doc
$ memo get -- 'doc=config/stores'
```
