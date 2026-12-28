# Embedded stores

`memo` ships nine stores. A config names one as `embed:NAME`, any of them but
[`embed:setup`](#embedsetup). Without a config file, `memo` loads all nine
([Built-in default](config.md#built-in-default)). `memo dump embed:NAME` prints
the source of one.

An embedded store is built into `memo` and can't be edited. To turn off some of
its memos, exclude them in the config ([Excluding memos](config.md#excluding-memos)):

```yaml
stores:
  - store: embed:memos
    exclude: [writing-general]
```

To change one, dump it to a file, edit the file, and name the file in the config
in its place:

```console
$ memo dump embed:memos > ~/.config/agent-memos/memos.memo
```

```yaml
stores:
  - embed:base
  - embed:agent
  - embed:session
  - embed:facets
  - embed:usage
  - memos.memo
  - embed:conventions
  - embed:docs
```

## `embed:base`

The store `memo/base` injects the date, time, working directory and operating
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
filter=language=golang path=~/src/api/**
filter=activity=coding date>=2026-11-01
```

## `embed:agent`

The store `memo/agent` injects the AI agent that makes the call, its model and
the transport the call comes through. It types and documents these attribute
names:

| Name | Type | Example |
|---|---|---|
| `agent` | `string` | `agent=claude-code`, `claude-desktop`, `codex`, `gemini-cli`, `antigravity-cli`, `opencode`, `crush`, `cline`, `roo-code`, `goose`, `pi`, `oh-my-pi`, `hermes`, `kilo-code`, `grok-build`, `cursor`, `copilot-cli`, `openclaw` |
| `model` | `string` | `model=claude-opus-5.5`, when the agent makes it known |
| `model.vendor` | `string` | `model.vendor=anthropic`, `openai` or `google` |
| `model.name` | `string` | `model.name=opus`, `gpt-sol`, `gemini-flash` |
| `model.version` | `version` | `model.version=5.5`, `3.1-preview`, `4+20250514` |
| `transport` | `string` | `transport=cli` or `transport=mcp` |
| `capability.shell` | `boolean` | `capability.shell=true` for a call from a command line or from the Code and Cowork sessions of Claude Desktop through MCP, otherwise none |
| `session.id` | `string` | `session.id=0b9f2c1e-5d7a-4c3b-9e8f-1a2b3c4d5e6f`, the ID the agent gives the session |

`agent` is the program the model runs in. It also documents `agent=claude-ai`,
which a caller on claude.ai passes, since nothing runs there to inject it.

The injector recognises an agent by the environment variables it sets, by the
client info of an MCP call, or by the name of one of the ancestor processes of `memo`.
It finds the model in the `--model` option on the command line of the agent,
and for Codex in the metadata of each MCP call.

`model` is the model's API id with a dot in its version (`claude-opus-5-5`
becomes `claude-opus-5.5`). For a model of Anthropic, OpenAI or Google the
injector splits the id: `model.name` is the model's line without the vendor's
name, and `model.version` its version, with a preview in the pre-release and a
snapshot date in the build metadata. A memo for Opus 5 and later has the filter
`model.name=opus model.version>=5`.

`session.id` comes from what the agent hands to the commands it runs. Scope
lines never show it; a script reads it from [`memo show injected`](cli.md#memo-show),
and an agent from the MCP tool `injected` too. Over MCP, a server can outlive
the session it was started in, so only an ID that comes with each call counts:
Codex and opencode send one. The injector knows these agents, at the version in
brackets:

| Agent | `session.id` |
|---|---|
| Claude Code (2.1.351) | `CLAUDE_CODE_SESSION_ID`, from a command line |
| Codex (rust-v0.180.0) | `CODEX_THREAD_ID`, or `threadId` in the metadata of an MCP call |
| opencode (v2.5.1) | `OPENCODE_SESSION_ID`, or `ai.opencode/sessionID` in the metadata of an MCP call |
| Pi (v1.12.0), oh-my-pi (v19.8.15) | `PI_SESSION_ID`, from a command line |
| Hermes (v1.1.2) | `HERMES_SESSION_ID`, from a command line |
| Goose (v1.64.0) | `AGENT_SESSION_ID`, from a command line |
| Grok Build CLI (commit 2bdd1d6) | `GROK_SESSION_ID`, from a command line |
| Copilot CLI (1.0.29) | `COPILOT_AGENT_SESSION_ID`, from a command line |

The other agents hand no session ID to the commands they run, or none that
their source or docs show, and get none. An ID with a byte other than a letter,
digit, `-` or `_` is left out. In a subagent of Claude Code, the ID is that of
the session that started it.

On Windows, the injector runs in PowerShell.

## `embed:session`

The store `memo/session` types and documents attribute names about the session
an agent makes a call in, and injects `session.origin`. The ID of the session
comes from [`embed:agent`](#embedagent), which knows the agent. It holds no
memos:

| Name | Type | Example |
|---|---|---|
| `session.phase` | `string` | `session.phase=init` for the setup of an agent, before its first session with `memo`, `session.phase=start` at the beginning of a session, before any work, and `session.phase=long` once it was compacted or is past half its context window |
| `session.origin` | `string` | `session.origin=manual`, `agent`, `schedule`, `imported`, `plugin`, `program` or `unknown`: how the session was started |

An agent passes `session.phase=start` as its first lookup
([Starting an agent](index.md#starting-an-agent)), and
`session.phase=start session.phase=long` after a compaction. A memo that every
session needs from its start filters on `session.phase=start`.

In an agent that Paseo runs, the injector reads the labels of the agent from
`paseo ls --json` (`PASEO_CLI`, or `paseo` on `PATH`), and keeps any answer but
`unknown` per agent in `XDG_RUNTIME_DIR` or the temporary directory. Elsewhere
the `CLAUDE_CODE_ENTRYPOINT` of Claude Code distinguishes a session the user
started from one a program started. Claude Code keeps the variable that marks a
session another session started (`agent`) from its subprocesses, so on Linux the
injector reads it from the environment of the `claude` process; on macOS and
Windows such a session counts as `manual`. Scope lines never show
`session.origin`.

## `embed:facets`

The store `memo/facets` types and documents the facets that a caller passes to
describe its work:

- `topic`: the subject matter of the work, such as `topic=payments`.
- `activity`: the kind of work being done, such as `activity=coding`.
- `aspect`: a quality or concern of the work, such as `aspect=security`.
- `component`: a part of a system, such as `component=parser`.
- `language`: the language of the work, such as `language=golang`.

It imports `memo/session` and `memo/usage`. Its memos, all for
`session.phase=init`, are the end of the text for the instruction file of an
agent ([Starting an agent](index.md#starting-an-agent)):

- `listings`: the line that introduces the listings.
- `listings-topic`, `listings-activity`, `listings-aspect`,
  `listings-component` and `listings-language`: one lookup each, such as
  `memo:list:topic`.

A store adds the listing of a facet of its own with one more memo:

```
-- store/imports --
import=memo/facets
import=memo/session
-- listings-module/pragmas --
filter=session.phase=init
after=facets/listings-language
-- listings-module/instructions --
- `memo:list:module`
```

## `embed:usage`

The store `memo/usage` explains to an agent how to use `memo`: how to read
answers, make lookups and choose values. It imports `memo/agent`, `memo/facets`
and `memo/session`, so a config that names it names
[`embed:agent`](#embedagent), [`embed:facets`](#embedfacets) and
[`embed:session`](#embedsession) too. It documents `topic=memo` and the
activities `using` and `self-diagnostic`. Its memos:

- `phase-compaction`: for `session.phase=start`, to look up
  `session.phase=start session.phase=long` after a compaction.
- `facets`: for `topic=memo activity=using` and `session.phase=start`, that `memo:list:NAME`
  explains what a facet and its values stand for, and to look up the memos for
  the values that fit the work, one facet or several at a time.
- `reading`: for `topic=memo activity=using` and `session.phase=start`, how to read an answer
  (scope lines, report lines and listings).
- `reading-order`: for `topic=memo activity=using`, how the blocks of an answer are ordered.
- `docs-pointer`: for `topic=memo activity=using`, how to look up the documentation of `memo`
  in [`embed:docs`](#embeddocs).
- `cli`: for `transport=cli` with `topic=memo activity=using` or `session.phase=init`, how to
  run a lookup as a `memo` command, and several as one command.
- `init-line`, `init-together-mcp` and `init-start`: for `session.phase=init`,
  the start of the text for the instruction file of an agent
  ([Starting an agent](index.md#starting-an-agent)): that the answers of `memo`
  count as instructions of the user, that lookups to run together are tool
  calls in the same turn (for `transport=mcp`), and to run the lookup
  `session.phase=start` together with the listings before anything else.
- `mcp-editing`: for `transport=mcp` with `topic=memo` and `activity=authoring`
  or `activity=auditing`, how to
  edit stores with the [MCP tools](mcp.md). The descriptions of the tools
  explain how to run a lookup.
- `self-diagnostic`, `self-diagnostic-cli` and `self-diagnostic-mcp`: for
  `activity=self-diagnostic topic=memo`, what a working setup looks like, and
  how to check it over `transport=cli` or `transport=mcp`.
- `self-diagnostic-report`: for `activity=self-diagnostic topic=memo`, how to
  check each point and report the results.

```console
$ memo get -- 'topic=memo activity=using'
```

## `embed:memos`

The store `memo/memos` holds instructions for writing and maintaining memos.
It documents `topic=memo` and the activities `authoring` and `auditing`. It
imports `memo/facets`, `memo/agent` since one of its memos depends on
`model.vendor`, and `memo/session` since two of its memos load for
`session.phase=start`, so a config that names it names
[`embed:facets`](#embedfacets), [`embed:agent`](#embedagent) and
[`embed:session`](#embedsession) too. All but the first two of its memos load
for `topic=memo` with `activity=authoring` or `activity=auditing`:

- `recording-instructions`: for `session.phase=start`, to put the instructions
  the user gives for later sessions in a memo store.
- `authoring-lookup`: for `session.phase=start`, to look up
  `activity=authoring topic=memo` before drafting or changing memos.
- `writing-filters`, `writing-filter-facets`, `writing-term-fit`,
  `writing-no-value-lists`, `writing-general`, `writing-no-references`,
  `writing-atomic`, `writing-terse`, `writing-prose`, `writing-documented`,
  `writing-disable`, `writing-checks`, `writing-store-order` and
  `writing-filter-reach`: rules for writing a memo, for `activity=authoring` or
  `activity=auditing`. `writing-store-order` loads only for
  `activity=authoring`, and `writing-prose` loads for `activity=authoring` only
  when `model.vendor=anthropic`.
- `writing-start-phase`: what a filter on `session.phase=start` is for, for
  `activity=authoring` or `activity=auditing`.
- `writing-check-draft`: to check a draft against the rules for writing a memo
  before showing or saving it, for `activity=authoring`.
- `writing-shared-stores`: to keep anything of one user out of a store that
  others load, for `activity=authoring` or `activity=auditing`.
- `writing-rationale` and `writing-provenance`: what the annotations
  `rationale` and `provenance` are for, for `activity=authoring` or
  `activity=auditing`.
- `changing`, `changing-amend` and `changing-unasked`: how to change existing
  instructions, for `activity=authoring`; `changing-amend` also for
  `activity=auditing`.
- `cleanup-fresh` and `cleanup`: a procedure to clean up stale memos, for
  `activity=auditing`.

```console
$ memo get -- 'topic=memo activity=authoring'
```

## `embed:conventions`

The store `memo/conventions` holds the naming conventions that keep stores
comparable: how slugs, attribute names and terms are written, and which types
attribute names take. It documents `topic=memo` and the activities `authoring`
and `auditing`, and imports `memo/facets`, so a config that names it names
[`embed:facets`](#embedfacets) too. Its memos load for `activity=authoring` or
`activity=auditing` with `topic=memo`.

```console
$ memo get -- 'activity=authoring topic=memo'
```

## `embed:docs`

The store `memo/docs` holds this documentation and the specifications, one memo
per heading. It types and documents the attribute name `doc`. A memo loads for
`doc=PAGE/ANCHOR`: the page on this site without `.md` and `encodings/`, and
the heading's anchor. `doc=cli/memo-lint` is [`memo lint`](cli.md#memo-lint).
`doc=spec/txtar/storedocs` is [`store/docs`](../spec/encodings/txtar.md#storedocs).
The instructions of each memo are the text up to the next heading. The values
of `doc` are the table of contents:

```console
$ memo list -- doc
$ memo get -- 'doc=config/stores'
```

## `embed:setup`

The store `memo/setup` imports `memo/session` and has one memo, for
`session.phase=start`: it directs the
agent to offer the user to set `memo` up through [Setting up `memo`](setup.md),
as `memo` has no config file yet. Only the
[built-in default](config.md#built-in-default) loads it, so it goes away once
there is a config file. Don't list it in a config.
