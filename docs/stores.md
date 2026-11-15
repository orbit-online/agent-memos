# Embedded stores

`memo` ships seven stores. A config names one as `embed:NAME`. Without a config
file, `memo` loads all seven ([Built-in default](config.md#built-in-default)).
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
  - embed:conventions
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

A call through MCP has no `path`. On Windows a `path` value starts with the
drive and takes `/` or `\` between directories, so `C:\Users\u\src\api` is
`path=C:/Users/u/src/api`. A filter on these names selects by time or place:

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
| `agent` | `string` | `agent=claude-code`, `claude-desktop`, `codex`, `gemini-cli`, `opencode`, `crush`, `cline`, `roo-code`, `goose` |
| `model` | `string` | `model=claude-opus-5.5`, when the agent makes it known |
| `model.vendor` | `string` | `model.vendor=anthropic`, `openai` or `google` |
| `model.name` | `string` | `model.name=opus`, `gpt-sol`, `gemini-flash` |
| `model.version` | `version` | `model.version=5.5`, `3.1-preview`, `4+20250514` |
| `transport` | `string` | `transport=cli` or `transport=mcp` |
| `capability.shell` | `boolean` | `capability.shell=true` for a call from a command line or from the Code and Cowork sessions of Claude Desktop through MCP, otherwise none |

`agent` is the program the model runs in. It also documents `agent=claude-ai`,
which a caller on claude.ai passes, since nothing runs there to inject it.

The injector recognises an agent by the environment variables it sets, by the
client info of an MCP call, or by the name of one of memo's ancestor processes.
It finds the model in the `--model` option on the command line of the agent,
and for Codex in the metadata of each MCP call.

`model` is the model's API id with a dot in its version (`claude-opus-5-5`
becomes `claude-opus-5.5`). For a model of Anthropic, OpenAI or Google the
injector splits the id: `model.name` is the model's line without the vendor's
name, and `model.version` its version, with a preview in the pre-release and a
snapshot date in the build metadata. A memo for Opus 5 and later has the filter
`model.name=opus model.version>=5`.

On Windows, the injector runs in PowerShell.

## `embed:facets`

The store `memo/facets` types and documents the facets that a caller passes to
describe its work:

- `topic`: the subject matter of the work, such as `topic=go`.
- `activity`: the kind of work being done, such as `activity=coding`.
- `aspect`: a quality or concern of the work, such as `aspect=security`.
- `component`: a part of a system, such as `component=parser`.

Its memos load for `topic=memo`. They tell the agent that `memo:list:NAME`
says what a facet and its values stand for, and to look up the memos for the
values that fit its work, one facet or several at a time.

## `embed:interface`

The store `memo/interface` tells an agent how to use `memo`. Its memos load
for `topic=memo`:

- `reading`: how to read an answer (scope lines, report lines and listings) and
  how to look up the documentation of `memo` in [`embed:docs`](#embeddocs).
- `cli`: for `transport=cli`, how to run a lookup as a `memo` command.
- `mcp-editing`: for `transport=mcp`, how to edit stores with the
  [MCP tools](mcp.md). The tools' descriptions say how to run a lookup.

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

## `embed:conventions`

The store `memo/conventions` holds the naming conventions that keep stores
comparable: how slugs, attribute names and terms are written, and which types
attribute names take. It documents `topic=memos` and the activities `authoring`
and `auditing`, and its memos load for `activity=authoring` or
`activity=auditing` with `topic=memos`.

```console
$ memo get -- 'activity=authoring topic=memos'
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
