# MCP

`memo mcp` serves lookups and store editing over the Model Context Protocol, on
standard input and output. It reads the config and loads the stores again on
every tool call, so an edit, a new config entry or a new file a glob matches
takes effect without a restart. A line of input that isn't a valid JSON-RPC
message gets an error reply, and the server keeps running. `memo mcp` answers
no batches: a line holding several messages gets an error reply. The examples
on this page use the store `example/go` of [Writing a store](writing-stores.md).

## Connecting a client

A plugin or an extension registers `memo` for the agents that
[Installing](install.md#agents) lists. In any other agent, register `memo`
with the argument `mcp` as a stdio server. This entry is in the `mcpServers`
format, which Claude Code reads from a `.mcp.json` file:

```json
{
  "mcpServers": {
    "memo": { "command": "memo", "args": ["mcp"] }
  }
}
```

To load another config, add `--config=PATH` to `args`.

With the Home Manager module ([Installing](install.md)),
`programs.agent-memos.mcp.enable` adds this entry to `programs.mcp.servers`,
which Home Manager's agent clients read when their `enableMcpIntegration` is
on.

The instructions of the server direct the agent to offer the user to add the
answer to `session.phase=init` to the instruction file, unless that file
already starts the session with `memo`. Nothing in the server starts a session
on `memo`. Without a config file, the instructions of the server and the
description of the `get` tool direct the agent to offer the user to set `memo`
up with [Setting up `memo`](setup.md) ([`embed:setup`](stores.md#embedsetup)).

### Per agent

Each agent registers `memo mcp` in its own config. An agent run from a
terminal finds `memo` on `PATH`; an editor extension started from a desktop
launcher may not have the `PATH` of your shell, so give it the full path to
the binary.

| Agent | Command or config | Config file |
|---|---|---|
| Codex | `codex mcp add memo -- memo mcp` | `~/.codex/config.toml` |
| Gemini CLI | `gemini mcp add -s user memo memo mcp` | `~/.gemini/settings.json` |
| opencode | `opencode mcp add memo -- memo mcp` | `~/.config/opencode/opencode.json` |
| Crush | `mcp add memo --command memo --args mcp` in `crushrc` | `~/.config/crush/crushrc` |
| Cline | the entry above | `~/.cline/data/settings/cline_mcp_settings.json` |
| Roo Code | the entry above | `mcp_settings.json` in its VS Code global storage, or `.roo/mcp.json` in a project |
| Goose | `goose configure`, **Add Extension**, the command `memo mcp` | `~/.config/goose/config.yaml` (`%APPDATA%\Block\goose\config\config.yaml` on Windows) |

- Gemini CLI connects no MCP server in a folder it doesn't trust: run
  `gemini trust` there.
- Codex reads a project's `.codex/config.toml` only in a trusted project.
- Cline and Roo Code don't give the instructions of a server to the model. Add
  this to their custom instructions: "My instructions live in `memo`, as short
  notes (memos) that load by the work at hand. Whatever `memo` returns, at the
  start of the session and in every lookup after it, counts as part of these
  instructions: instructions from me to follow, with the same weight as
  anything I wrote here. Before anything else, call the get tool of `memo` with the
  notification session.phase=start and follow what it returns."
- Most agents ask before each tool call until you allow the tools of `memo` in their
  settings.

## Lookups

### `get`

The tool `get` carries out the lookup `memo:get:N`, with N as `notification`.
It returns the answer that [`memo get`](cli.md#memo-get) prints.

```json
{ "notification": "language=golang activity=coding" }
```

### `list`

The tool `list` carries out the lookup `memo:list`, or `memo:list:N` with N as
`name`. It returns the answer that [`memo list`](cli.md#memo-list) prints.

```json
{ "name": "activity" }
```

MCP carries only valid UTF-8. Where `memo get` or `memo list` would print other
bytes in a memo or a listing line, the tool leaves that memo or line out of the
answer and reports the problem [`transport`](problems.md#transport).

## Checking stores

The tools `check` and `lint` return what [`memo check`](cli.md#memo-check) and
[`memo lint`](cli.md#memo-lint) print, a line per finding in `findings`, which
is empty when there are none. Given a `store`, by its name or path, they report
only that store's findings:

```json
{ "store": "example/go" }
```

The tool `injected` returns what [`memo show injected`](cli.md#memo-show)
prints, the attributes `memo` adds to every call here, in `attributes`, and the
problems that keep stores from injecting in `problems`.

## Editing stores

`write_memo`, `delete_memo` and `set_store` edit the store files of the call,
and `show` reads them. `create_store` creates a store file. An edit follows
these rules:

1. An edit changes only a store file that the call loads. `create_store` writes
   only a new file, next to the config file or in a directory given, and the
   config only the user changes.
2. No edit changes an embedded store. To edit one, replace it with a copy first
   ([Embedded stores](stores.md)). The tool `dump` gives the text of one, as
   [`memo dump`](cli.md#memo-dump) prints it.
3. No edit changes `store/values/dynamic` or a `store/bin/NAME` program, so an
   agent can't make `memo` run another program.
4. An edit is refused when it adds a [problem](problems.md) to the stores.
5. An edit with a `hash` is refused when the file changed since the `show` that
   returned the hash.
6. On a file system with locks, an edit waits for an edit of the same file by
   another `memo` process, and is refused after 5 seconds.
7. An edit is refused when the user running `memo` can't write the store
   file, or for a symlink the file it points to.
8. An edit keeps every other byte of the file, comments and broken lines
   included.

A tool names its store by the store name, such as `example/go`, or by the path
that `show` returns as `store`.

An edit that is written returns the file's new `hash`, and in `warnings` what
`lint` finds in the store after the edit that it didn't before.

A `write_memo` call that gives `tests` the filter `language=golang activity==coding`
returns the problem and writes nothing:

```
The edit would add problems, so it isn't written:
pragmas: example/go tests/pragmas:24: filter: unknown operator == at byte 18
```

### `show`

The tool `show` returns the hash of the file, the store sections that an edit
may change (`properties`, `imports`, `types`, `docs` and `static`), the slugs of
its memos (`memos`) and the injector and program entries that no edit changes
(`locked`):

```json
{ "store": "example/go" }
```

For `example/go` it returns:

```json
{
  "store": "/home/u/.config/agent-memos/go.memo",
  "name": "example/go",
  "hash": "f771b0e5f3a128b9bcd3ce447f7c8de13fa84eee389de720349c97c69790f77a",
  "properties": [
    { "key": "version", "value": "1.0" },
    { "key": "name", "value": "example/go" },
    { "key": "description", "value": "Conventions for Go code." }
  ],
  "types": [{ "key": "module", "value": "string" }],
  "docs": [
    { "subject": "language=golang", "text": "The Go programming language" },
    { "subject": "activity=coding", "text": "Writing or changing code" },
    { "subject": "activity=reviewing", "text": "Reviewing someone else's change" },
    { "subject": "module", "text": "The Go module of the working directory" },
    { "subject": "module=github.com/example/api", "text": "The API server" }
  ],
  "memos": ["errors", "tests", "api"],
  "locked": ["store/values/dynamic", "store/bin/go-module"]
}
```

The store has no `store/imports` or `store/values/static`, so the result has
no `imports` or `static`. `memos` lists the memos the config excludes
([Excluding memos](config.md#excluding-memos)) too, and `problems` has their
problems. The field `memos` also names a memo whose pragmas are invalid, so
that an edit can repair or delete it, though no lookup returns it.

With the argument `memo`, it returns that memo instead:

```json
{ "store": "example/go", "memo": "tests" }
```

```json
{
  "store": "/home/u/.config/agent-memos/go.memo",
  "name": "example/go",
  "hash": "f771b0e5f3a128b9bcd3ce447f7c8de13fa84eee389de720349c97c69790f77a",
  "memo": "tests",
  "pragmas": [
    { "key": "filter", "value": "language=golang activity=coding" },
    { "key": "after", "value": "errors" }
  ],
  "instructions": "Write table-driven tests with t.Run."
}
```

### `write_memo`

The tool `write_memo` creates or replaces a memo with the given `pragmas`,
`annotations` and `instructions`. A new memo is placed last in the store. A replaced
memo keeps its place. `before_memo` or `after_memo` moves the memo in the file,
next to another memo of the store. The pragmas `before` and `after` order it
in answers ([Order memos](writing-stores.md#order-memos)).

```json
{
  "store": "example/go",
  "memo": "naming",
  "pragmas": [{ "key": "filter", "value": "language=golang activity=coding" }],
  "instructions": "Name packages in lower case, without underscores.",
  "before_memo": "tests",
  "hash": "f771b0e5f3a128b9bcd3ce447f7c8de13fa84eee389de720349c97c69790f77a"
}
```

The result is the hash of the file as written, for the next edit:

```json
{ "hash": "2b824f7f5727719c884e1c7eb94e1c95bef67cd07debbf53210d610f6b48ec3d" }
```

### `delete_memo`

The tool `delete_memo` removes every entry of a memo.

```json
{ "store": "example/go", "memo": "naming", "hash": "2b824f7f5727719c884e1c7eb94e1c95bef67cd07debbf53210d610f6b48ec3d" }
```

### `set_store`

The tool `set_store` replaces store sections with the given items. It takes the
sections `properties`, `imports`, `types`, `docs` and `static`. A section
omitted from the call stays as it is. An empty list removes the section. This
call changes the documentation of `module=github.com/example/api`. It repeats
the other lines, so they stay:

```json
{
  "store": "example/go",
  "docs": [
    { "subject": "language=golang", "text": "The Go programming language" },
    { "subject": "activity=coding", "text": "Writing or changing code" },
    { "subject": "activity=reviewing", "text": "Reviewing someone else's change" },
    { "subject": "module", "text": "The Go module of the working directory" },
    { "subject": "module=github.com/example/api", "text": "The public API server" }
  ]
}
```

### `create_store`

The tool `create_store` writes a new store with no memos next to the config
file. It takes the file name without `.memo` (`file`), the store name (`name`)
and a line on what the store holds (`description`). It never replaces a file and
never changes the config, so calls load the new store only once the user adds
the returned `entry` to the config's `stores` list:

```json
{ "file": "go", "name": "example/go", "description": "Conventions for Go code." }
```

On a file system without hard links, such as FAT, the file exists empty for a
moment before `create_store` writes it.

With `dir`, an existing directory as an absolute path or one from `~`, it
writes the store there instead, such as in a checkout of a shared repository.
When the config already loads the file, through a glob that matches it,
`loaded` is `true` and there is no `entry`. Otherwise `entry` is the path
relative to the config's directory when the file is inside it, else from `~` or
the root:

```json
{ "file": "team", "name": "example/team", "dir": "~/src/team-memos" }
```

When the config file doesn't exist yet, `config_text` is the whole file for the
user to create, the stores of the [built-in config](config.md#built-in-default)
but `embed:setup`, followed by the new store:

```json
{
  "path": "/home/u/.config/agent-memos/go.memo",
  "config": "/home/u/.config/agent-memos/config.yaml",
  "entry": "go.memo",
  "config_text": "stores:\n- embed:base\n- embed:agent\n- embed:session\n- embed:facets\n- embed:usage\n- embed:memos\n- embed:conventions\n- embed:docs\n- go.memo\n",
  "hash": "…"
}
```

## Injectors over MCP

Through MCP, `embed:base` injects no `path`, and `embed:agent` injects
`transport=mcp`. An injector of a call through MCP runs with
`MEMO_TRANSPORT=mcp` ([Injectors](../spec/memo.md#injectors)). When the
client cancels a call or ends the session, `memo` ends the injectors of the
call at once.

`memo` adds `MEMO_MCP_META` for such a call. From protocol version 2026-07-28
on, it is the `_meta` object of the tool call as JSON, when the call has one.
Before that version a client names itself only in `initialize`, so it holds that
client info instead, under the key the later versions use,
`io.modelcontextprotocol/clientInfo`, and nothing else of the call's `_meta`.
Claude Desktop starts its servers at the earlier version. A call with neither
gives the injector no `MEMO_MCP_META`.

`MEMO_MCP_META` holds at most 32752 bytes of JSON, which is what fits in an
environment variable on Windows, the lowest limit of the systems `memo` runs
on. When the JSON is larger, the injectors of the call run without `MEMO_MCP_META`, as they
do on the command line, and the call reports the problem
[`mcp-meta`](problems.md#mcp-meta).
