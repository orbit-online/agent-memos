# Command line

Run `memo --help` for the command forms and the default config path on
this machine. Commands that load stores accept `--config=PATH`. If the
default file is missing, `memo` uses its built-in stores, including setup.
A missing file you name explicitly is a config problem.

Where supported, `--store=PATH` selects a single file or `embed:NAME`.
Repeat it in store order. Even one `--store` replaces the entire config
selection, including exclusions and built-ins. Paths on the command line
start in the working directory. `memo` takes them literally, without
the config file's glob or home directory expansion.

**Trust the stores you load.** By default, `get`, `list`, `show injected`,
`check` and some MCP tools can run programs supplied by stores.
For a first inspection of an unfamiliar file, use
`memo check --no-injectors --store=migrations.memo` and
`memo lint --store=migrations.memo`. Review the programs yourself
before running them.

## memo get

Print the instructions that apply to one set of facts.

```text
memo get [--config=PATH] [--store=PATH]... [--] [NOTIFICATION...]
```

Pass concrete `NAME=VALUE` attributes. `memo` joins the arguments with
one space. Use `--` to end option parsing. With no arguments or an
empty string, only injected facts count. No facts carry over between
calls.

```sh
memo get -- 'topic=migrations activity=reviewing'
memo get -- topic=migrations activity=planning activity=reviewing
memo get -- 'topic=release\ notes'
```

The second call supplies two activities. The third supplies one value
containing a space. The shell quotes preserve the backslash that
`memo` needs. See [Notifications](../spec/memo.md#notifications)
for the other escapes.

An explicit name replaces **all** its injected values, even when the
call starts the attribute with `NAME=` and the rest is malformed.
With just the [migration store](first-memo.md#give-the-reminder-a-filter),
correcting one extra `=` changes the answer as follows.

```console
$ memo get --store=migrations.memo -- 'topic=migrations activity==reviewing'
MALFORMED: syntax: activity==reviewing
$ memo get --store=migrations.memo -- 'topic=migrations activity=reviewing'
OK

SCOPE: topic=migrations activity=reviewing
Identify any data the rollback would fail to restore.
```

Read stdout from the first line. An answer starts with `OK` or one or
more reports. `OK` alone means no match.

- `MALFORMED: REASON: ATTRIBUTE` identifies each omitted input once,
  in first occurrence order. Fix the syntax or the value for the
  reported type and retry the whole call.
- `BROKEN: NAME: DETAIL` identifies problems with the setup. These
  lines follow any `MALFORMED:` lines in byte order.

Usable instructions can follow either report after a blank line.
Each `SCOPE:` applies up to the next scope. `general` applies
throughout. Keep the order and scopes together. Ordering pragmas can
take precedence over grouping by scope and file order. The CLI writes
bytes directly, so output such as a path can contain invalid UTF-8.
Over [MCP](mcp.md#get), invalid UTF-8 in the scope or instructions
causes the whole block to be omitted with `BROKEN: transport:`.

**Store selection** — `--config` selects a config file. Repeated
`--store` options replace its stores in the order given. Lookups can
run their injector programs. Load only trusted stores.

**Exit status** — 0 even with reports, 64 for incorrect command usage,
74 for a failed write. Check the header even after a successful exit.

## memo list

Find names and values to pass to `memo get`.

```text
memo list [--config=PATH] [--store=PATH]... [--] [NAME]
```

| Call | Result |
| --- | --- |
| `memo list` or `memo list -- ''` | Attribute names, omitting those the stores inject automatically. |
| `memo list -- NAME` | The name and the values that filters mention for it. Pass one name, such as `activity`. |

The list depends on where you run the command. For example, if the stores
inject `os=linux` and `os=unix`, a filter that requires `os=windows`
contributes nothing. You can still ask about any name. Even an unknown
name gets a line of its own. A name dropped because of an unknown type
gets no line.

Names and values appear once each, in order of first mention in the
eligible filters. For example, a store with the filter
`topic=migrations activity=reviewing` and a description of `reviewing`
can give this line in `memo list -- activity`.

```text
activity=reviewing # Examining a proposed change for problems
```

Copy the part before ` # ` and keep any escapes. For a migration review,
use `memo get -- 'topic=migrations activity=reviewing'`. A listed value
alone doesn't guarantee a match. Even `activity!=reviewing` puts
`activity=reviewing` in the list.

- `[matching=glob]` marks a pattern. Supply a concrete value that matches it.
- `[type=...]` gives the type of a name. The default is `string`.
- Drop one leading `\` from the documentation after any tags.

The CLI can print invalid UTF-8. Over [MCP](mcp.md#list), invalid
UTF-8 in a name or value costs the whole line. If only the
documentation is affected, the line survives without it. Both
omissions produce `BROKEN: transport:` over MCP.

**Store selection** — Use trusted stores only. Listing can run their
injector programs. `--config=PATH` selects a config file. One or more
`--store=PATH` options replace the configured stores in the order given.
Use `--` before a name that looks like an option.

**Exit status** — 0 for a listing on stdout, even if a leading `BROKEN:`
report in place of `OK` means it may be incomplete. 64 for a usage error
such as passing `activity=reviewing` or two names. 74 if writing the
output fails.

## memo check

Find problems that can cost you instructions, values or whole stores.
Run this before relying on an empty lookup.

```text
memo check [--config=PATH] [--store=PATH]... [--format=FMT] [--no-injectors]
```

```sh
memo check --no-injectors --store=migrations.memo
memo check --format=github --store=migrations.memo
```

- `--no-injectors` skips running programs. Static values still count.
  Omit it only for trusted stores to include runtime failures.
- `--config` selects a config. One or more `--store` options replace
  its stores in the given order. Include dependencies to check how
  the stores work together.
- `--format=text` (default) prints `error: NAME: DETAIL` on stdout,
  one line per problem. `--format=github` emits GitHub Actions error
  annotations with locations where available.

An excluded memo's own errors stay out of the report. To check the
whole file, pass it with `--store`. A disabled memo still gets checked.

**Exit status** — 0 and no output for a clean check, 1 for problems,
64 for bad usage or format, 74 for a failed write. Run `memo lint`
separately for warnings.

## memo lint

Look for likely mistakes that can survive a clean `memo check`.
For example, a memo with instructions and no filter never matches.

```text
memo lint [--config=PATH] [--store=PATH]... [--format=FMT]
```

```sh
memo lint --store=migrations.memo
memo lint --store=embed:base --store=embed:agent --store=embed:session \
  --store=embed:facets --store=embed:usage --store=migrations.memo
```

The [migration store](first-memo.md#give-the-reminder-a-filter)
documents two values. The first call warns because the file alone
lacks definitions for the names `topic` and `activity`. Adding just
`embed:facets` supplies those names but leaves that store's own
reference to `usage/init-start` unresolved and `session.phase`
undocumented. The second call includes the dependencies and exits
0 with no output. If your config already loads this combination,
run `memo lint` to check it alongside your other stores.

- `--config` selects a config file. One or more `--store` options
  replace its stores in the given order and bypass exclusions.
  Configured exclusions suppress findings inside the excluded memos.
- `--format=text` (default) prints `warning: NAME: DETAIL` on stdout,
  one line per warning. `--format=github` emits GitHub Actions warning
  annotations with locations where available.

Lint never runs injectors. A file that fails to load can have no
warnings at all. Use `memo check --no-injectors` alongside lint for
a static review.

**Exit status** — 0 and no output for no warnings, 1 for warnings
in either format, 64 for bad usage or format, 74 for a failed write.

## memo show injected

Print the facts a CLI lookup starts with here, before any explicit
attributes replace them. This runs injectors. Use trusted stores only.

```text
memo show injected [--config=PATH] [--store=PATH]...
```

```sh
memo show injected --store=embed:base
```

Look for `path=` followed by the working directory. The base store
omits that fact over MCP. Compare with the [injected tool](mcp.md#injected)
in the agent's own session.

Each stdout line is a raw `NAME=VALUE`. Split at the first `=`. A
space in a value is literal here and needs escaping in `memo get`.
`--config` selects a config file. Repeated `--store` options replace
its stores in the order given.

**Exit status** — 0 on success, 1 for problems on stderr. Usable
values still go to stdout. Bad usage exits 64, a failed stdout write 74.

## memo show excluded

List the memos that the config actually excludes. Use `--config` for
another config file. This command accepts no `--store` and runs no
injectors.

```text
memo show excluded [--config=PATH]
```

For this example, put the following `config.yaml` beside the
[migration store](first-memo.md#give-the-reminder-a-filter).

```yaml
stores:
  - store: migrations.memo
    exclude: [review-rollback]
```

```console
$ memo show excluded --config=config.yaml
migrations.memo review-rollback
```

Stdout gives the loaded path or embedded identifier and the slug,
in store and memo order. A pattern matching nothing produces no line.
On stderr, `# ` notes identify remaining memos whose `before` or
`after` refers to an excluded memo.

**Exit status** — 0 even with notes, 1 for loading problems on stderr
(possibly alongside results), 64 for bad usage, 74 for a failed stdout
write.

## memo dump

Write one complete embedded store to stdout, byte for byte. The store
needn't appear in the config. No injector runs.

```text
memo dump embed:NAME
```

```sh
memo dump embed:facets > facets-copy.memo
```

Choose a fresh destination. Shell redirection can truncate an existing
file even if the command fails. To use the copy, replace `embed:facets`
in the config with its path.

The available names are `base`, `agent`, `session`, `facets`, `usage`,
`memos`, `conventions`, `docs` and `setup`. Include the `embed:` prefix.

**Exit status** — 0 on success, 64 for an unknown store or bad usage,
74 for a failed write.

## memo mcp

Start an MCP server on stdin and stdout. Give the client executable
`memo` and first argument `mcp`.

```text
memo mcp [--config=PATH] [--store=PATH]...
```

```sh
memo mcp --store=migrations.memo
```

`--config` selects a file to read again on each tool call. Any
`--store` options select a fixed list of stores instead, in argument
order. File contents can still change. The startup instructions the
server offers depend on the setup at launch.

Use trusted stores. Some tools run injectors and others can write
files with the server's permissions. See [MCP tools](mcp.md) for
arguments and results and [Connect a custom client](client.md) for a
complete exchange.

**Exit status** — 0 on normal completion, 64 for bad usage, 74 for
a server I/O failure. A tool error is a response within the session.

## memo lsp

Start the language server for `.memo` files over stdin and stdout.
Use LSP framing with `Content-Length`.

```text
memo lsp [--config=PATH] [--store=PATH]...
```

```sh
memo lsp --config=config.yaml
```

`--config` selects a config file. Repeated `--store` options replace
its stores in argument order. The editor's open documents also take
part in analysis. Previews use unsaved text and static values. The
server never runs injectors. See [editor setup](editors.md).

**Exit status** — 0 after `shutdown` and `exit`, 1 for a server error
or termination without `shutdown`, 64 for bad usage.

## memo hook claude-code

Handle one Claude Code hook event as JSON on stdin. The command uses
neither config nor stores. It acts only on `PreToolUse` with a nonempty
`agent_id`.

```text
memo hook claude-code
```

For example, this event adds `session.origin=agent` to the lookup.

```json
{"hook_event_name":"PreToolUse","agent_id":"child","tool_name":"mcp__memo__get","tool_input":{"notification":"topic=migrations"}}
```

```json
{"hookSpecificOutput":{"hookEventName":"PreToolUse","updatedInput":{"notification":"topic=migrations session.origin=agent"}}}
```

- `mcp__memo__get` and `mcp__plugin_agent-memos_memo__get` get the
  extra attribute if `notification` is a string and supplies no valid
  `session.origin`.
- `Bash` gets `export MEMO_CLAUDE_SUBAGENT=1; ` before every nonempty
  command unless it already starts with that exact prefix. This affects
  all commands the matcher sends to the hook.

Other input fields in `tool_input` survive the change. Changed inputs
can prompt for permission again. See [Claude Code subagents](install.md#claude-code-subagents)
for the plugin's coverage and optional matchers.

**Exit status** — 0 with the update on stdout, or 0 with no output
when nothing changes. Bad usage exits 64. Failure to decode the input
or write the update exits 74 with a message on stderr.

## memo --help

```sh
memo -h
memo --help
```

`-h` and `--help` print the command forms and the resolved default
config path (`none` if unavailable) on stdout. Success exits 0 and
a failed write exits 74.

## memo --version

```sh
memo --version
```

Print the build version on stdout. Both servers report the same
version, which can be `(devel)` for a local build. Success exits 0
and a failed write exits 74.
