# Built-in stores

Use the `embed:` identifiers below in [config.yaml](config.md#keys)
or with `--store`. In a file's [imports](format.md#storeimports)
use the internal name instead, for example `import=memo/facets`.
Imports refer to stores already selected for the call.

The first eight entries below are the usual set in load order.
Without a default config file, `memo` adds a ninth for setup. An
explicit list replaces the defaults.

Inspect one without running its programs with `memo dump embed:facets`
or the MCP `dump` tool. To see the facts available in a particular
session, use `memo show injected` or the MCP `injected` tool. Those
calls run injectors from the selected stores.

## `embed:base`

`memo/base` supplies these facts through a shell program on Unix or
PowerShell on Windows.

| Name | Type | Value |
| --- | --- | --- |
| `date` | `full-date` | Local calendar date |
| `time` | `partial-time` | Local time of day |
| `datetime` | `date-time` | Current instant in UTC |
| `path` | `path` | Working directory on the CLI, omitted over MCP |
| `os` | `string` | `linux` and `unix` on Linux, `darwin` and `unix` on macOS, `windows` on Windows, `unix` on other Unix systems |

Injected `os` is left out of scope labels. To target Unix systems,
use `os=unix`. To target macOS alone, use `os=darwin`. With more than
one value, `os!=linux` can match Linux through its `unix` value.

## `embed:agent`

`memo/agent` supplies `transport=cli` or `transport=mcp` and tries
to identify the caller from the environment, processes and MCP
metadata. Detection depends on what the host exposes.

- `agent` identifies the calling application. `model` is the model's
  API identifier. When recognised, it can also supply `model.vendor`,
  `model.name` and `model.version`. Only `model.version` has type
  `version`. The others are strings. These injected identities stay
  out of scope labels.
- `capability.shell` is a boolean. CLI calls get `capability.shell=true`,
  as do MCP calls from clients identified as `local-agent-mode-*`.
  An absent value doesn't satisfy a filter for `false`.

Use `memo dump embed:agent` to inspect detection for your build.
Avoid relying on a detected identity for access control.

## `embed:session`

`memo/session` defines two strings. The caller supplies `session.phase`.
Use `init` to get text for an agent's startup instructions, `start` at
the beginning of a session and `long` for a long or compacted session.

The store injects `session.origin` and leaves it out of scope labels.
Possible values are `manual`, `agent`, `schedule`, `imported`, `plugin`,
`program` and `unknown`. Detection is approximate. An unmarked session
can count as `manual`.

Paseo detection consults session labels through the Paseo CLI and
caches known origins by agent ID. Codex subagent detection compares
session and thread IDs. For Claude Code, see the
[optional subagent hook](install.md#claude-code-subagents).

## `embed:facets`

`memo/facets` defines five string attributes for describing work.

| Name | What to supply |
| --- | --- |
| `topic` | What the task concerns, such as `migrations` |
| `activity` | What you're doing, such as `reviewing` |
| `aspect` | A particular concern or quality |
| `component` | The part of a system involved |
| `language` | The language of the code involved |

The store also supplies startup text for listing them. It imports
`memo/session` and `memo/usage`. Other stores can document additional
values without redeclaring the types.

## `embed:usage`

`memo/usage` supplies instructions for looking up memos and reading
answers. Its `session.phase=init` text depends on the transport, so
request it through the interface the agent will use. `session.phase=start`
returns guidance for the session itself.

Use `topic=memo activity=using` for lookup guidance or
`topic=memo activity=self-diagnostic` for a setup check. The store
imports `memo/agent`, `memo/facets` and `memo/session`.

## `embed:memos`

`memo/memos` guides an agent writing or maintaining rules. It supplies
a startup reminder and more detail for `topic=memo activity=authoring`
or `topic=memo activity=auditing`. It imports `memo/agent`,
`memo/facets` and `memo/session`.

## `embed:conventions`

`memo/conventions` supplies naming guidance alongside the writing
and review instructions for `topic=memo activity=authoring` and
`topic=memo activity=auditing`. It imports `memo/facets`.
[Replace this store](customise.md#change-a-built-in-instruction)
if your team uses its own conventions.

## `embed:docs`

`memo/docs` supplies documentation by section. Use `memo list -- doc`
to find the addresses in your installed build. For example,
`memo get -- 'doc=cli/memo-lint'` asks for the CLI lint entry.
Over MCP, pass `{"notification":"doc=cli/memo-lint"}` to `get`.

Each heading has its own address. A parent section doesn't include
the full text of its subsections. Specification sections start with
`spec/`, for example `doc=spec/memo/notifications`.

To follow a GitHub link offline, find the page and heading in the
`doc` listing. For example, `docs/mcp.md#write_memo` corresponds to
`doc=mcp/write_memo`. If the config omits this store, run
`memo list --store=embed:docs -- doc` and use the same override on
the documentation lookup.

## `embed:setup`

`memo/setup` adds a setup offer to `session.phase=start` when
`memo` falls back to its built-ins. It imports `memo/session`.
Leave it out of a regular config. The [setup procedure](setup.md)
it points to is in `embed:docs`.
