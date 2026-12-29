# Command line

`memo` answers lookups, checks stores, serves the MCP and language server
protocols. The examples on this page use the config of [Config](config.md) and
the store `example/go` of [Writing a store](writing-stores.md).

```
memo get [options] [--store=PATH]... [--] [NOTIFICATION...]
memo list [options] [--store=PATH]... [--] [NAME]
memo check [options] [--store=PATH]... [--format=FMT] [--no-injectors]
memo lint [options] [--store=PATH]... [--format=FMT]
memo mcp [options] [--store=PATH]...
memo lsp [options] [--store=PATH]...
memo show injected [options] [--store=PATH]...
memo show excluded [options]
memo dump STORE
memo hook claude-code
memo -h | --help
memo --version
```

`memo --version` prints the tag for a release, a Go pseudo-version with the
commit for `go build` in a git checkout, `0-unstable-` with the date and
commit of the source for the Nix package, and `(devel)` for a build without
version data. The MCP and language servers report the same version in
`serverInfo`. Every command except `dump` and `hook` loads the configured stores.
The options [`--store`](config.md#--store) and `--config` select other
stores ([Config](config.md)).

## `memo get`

`memo get` carries out the lookup `memo:get:N`. It prints the memos that cover
the notification N. N is one argument, or several that are joined with
spaces, which reads the same since a space in a value is written `\ `. Put
`--` before it, since a notification can start with `-`.

```console
$ memo get -- 'language=golang activity=coding'
OK

SCOPE: language=golang activity={coding,reviewing}
Wrap errors with fmt.Errorf("...: %w", err).

SCOPE: language=golang activity=coding
Write table-driven tests with t.Run.
```

The answer opens with its report lines, or `OK` when there are none. Each
`SCOPE:` line applies to the blocks below it.
[Output](../spec/memo.md#output) in the specification defines the answer.

A malformed attribute in N is omitted and reported in a `MALFORMED:` line:

```console
$ memo get -- 'language=golang activity==coding'
MALFORMED: syntax: activity==coding
```

## `memo list`

`memo list` carries out the lookup `memo:list`. It prints the attribute names a
caller can pass, with their documentation.

```console
$ memo list
OK

session.phase # How far the session has come, from its start to a long run
topic # The subject matter of the work
activity # The kind of work being done
doc # A section of memo's docs or specs: its page without .md and encodings/, and its anchor
language # The language of the work
```

With NAME it carries out the lookup `memo:list:N`, with N as NAME, and prints
the values that filters name for NAME.

```console
$ memo list -- activity
OK

activity # The kind of work being done
activity=using # Using a tool: running it and reading what it returns
activity=self-diagnostic # Checking that the agent's setup works as its config says
activity=authoring # Text that tells its reader what to do
activity=auditing # Checking existing work against its rules
activity=coding # Writing or changing code
activity=reviewing # Reviewing someone else's change
```

Both forms count only the filters that overlap the injected attributes of the
call ([Lookups](../spec/memo.md#lookups)): outside `~/src/api`, a value isn't
listed when only filters with `path=~/src/api/**` name it. Without NAME,
`memo list` leaves out the names that the call injects, such as `date` and
`path`.
[Listings](../spec/memo.md#listings) defines the lines and their comments.

## `memo check`

`memo check` prints every problem of the config, the stores and their injected
attributes, one per line. It exits 1 when there is one. Here `go.memo` imports the
store `example/team`, which the config doesn't load. The file starts:

```
-- store/properties --
version=1.0
name=example/go
description=Conventions for Go code.
-- store/imports --
team=example/team
```

```console
$ memo check
error: import: example/go store/imports:6: imports example/team, which isn't loaded
```

Each line is `error: PROBLEM: DETAIL`. [Problems](problems.md) lists every
problem name.

`memo check --no-injectors` runs no [injector](../spec/memo.md#injectors) and
leaves out the problems that only an injector shows: one that fails, and a
value it gives that is malformed or doesn't fit its type. Use it on stores
whose programs you don't trust, such as those of a pull request.

## `memo lint`

`memo lint` prints the [warnings](problems.md#warnings) in the stores, one per
line. A warning is valid but likely unintended. It exits 1 when there is one. Here the filter of `tests` is `language=golang kind=unit`, and no loaded store documents
the attribute name `kind`:

```console
$ memo lint
warning: undocumented: example/go tests:24: no loaded store documents kind
```

Each line is `warning: NAME: DETAIL`. [Warnings](problems.md#warnings) lists
every warning by its NAME.

A `lint-ignore` comment in the store ignores an intended warning by its NAME.
This one ignores the warning above in the memo `tests`:

```
-- tests/pragmas --
# lint-ignore-memo undocumented
filter=language=golang kind=unit
after=errors
```

- `# lint-ignore NAME` in a key-value section or `store/docs` ignores NAME
  on the next line that isn't a comment.
- `# lint-ignore-memo NAME` in a memo's `pragmas` or `annotations` ignores
  NAME in the whole memo.
- `# lint-ignore-file NAME` before the first entry ignores NAME in the whole
  file.

Separate several names with commas, as in
`# lint-ignore-memo undocumented,unknown-lookup`. Problems can't be ignored. A
name that ignores no warning, or that isn't the name of a warning, is the
warning `unused-ignore`, which no comment ignores. A name followed by `?`, as
in `# lint-ignore-memo undocumented?`, is no `unused-ignore` when it ignores no
warning.

## `memo mcp`

`memo mcp` serves lookups and store editing over the Model Context Protocol on
standard input and output. [MCP](mcp.md) describes its tools. A line of input
that isn't a valid JSON-RPC message gets an error reply, and the server keeps
running.

## `memo lsp`

`memo lsp` serves a language server for store files on standard input and
output. [Editors](editors.md) sets it up in an editor.

## `memo show`

`memo show` prints what `memo` knows, without a lookup.

`memo show injected` prints the attributes a `get` injects here, one
`NAME=VALUE` per line, in the order of the notification. It runs the same
injectors a `get` does, so a script can read a value from `memo` instead of
from wherever its injector gets it:

```console
$ memo show injected --store=embed:base
date=2026-10-28
time=10:09:16
datetime=2026-10-28T09:09:16Z
path=/home/u/src/app
os=linux
os=unix
```

The values of the last store that claims a name are the ones printed
([Store order](config.md#store-order)). It prints the problems
[`memo check`](#memo-check) prints to standard error, and exits 1 when there is
one. A value that doesn't fit its type is such a problem, and isn't printed.

`memo show excluded` prints the memos the config excludes
([Excluding memos](config.md#excluding-memos)), one per line: the store as
loaded, a space and the slug, in store order. After each, it prints to standard
error a line starting with `# ` for every `before` or `after` pragma of a
present memo that refers to it, since that pragma now resolves to nothing. It
prints the problems of the stores to standard error too, and exits 1 when there
is one:

```console
$ memo show excluded
embed:memos writing-filter-facets
# writing-term-fit orders after it
embed:memos writing-general
# writing-no-references orders after it
```

## `memo dump`

`memo dump embed:NAME` prints the source of an embedded store. Use it to start
a store file that replaces an embedded store:

```console
$ memo dump embed:facets > ~/.config/agent-memos/facets.memo
```

## `memo hook claude-code`

Reads one Claude Code [PreToolUse](https://code.claude.com/docs/en/hooks#pretooluse)
event on standard input. For a subagent it writes a hook response with
`updatedInput` on standard output. It leaves permission decisions to Claude
Code. For the main session and tools it doesn't handle it writes nothing.

The Claude Code plugin registers this hook for its MCP `get` tool. To use
`memo` through Bash, make sure `memo` is on the hook's PATH and merge this
entry into `~/.claude/settings.json`. Keep any existing `PreToolUse` entries.

```json
{
  "hooks": {
    "PreToolUse": [{
      "matcher": "^Bash$",
      "hooks": [{"type": "command", "command": "memo hook claude-code"}]
    }]
  }
}
```

The hook prefixes every subagent Bash command with
`export MEMO_CLAUDE_SUBAGENT=1; ` so that scripts and pipelines inherit the
marker. Claude Code checks the rewritten command against permission rules,
so even a command that used to run automatically can prompt for approval.

For a standalone MCP server named `memo`, use `^mcp__memo__get$` as the
matcher for MCP alone, or `^(Bash|mcp__memo__get)$` for both. If the hook
already covers MCP, extend its matcher instead of adding a second entry.

For MCP the hook adds `session.origin=agent` to the notification unless it
already specifies an origin. Only `get` takes a notification. Other MCP tools,
including `injected`, still report the server's view of the session.
See [the session store](stores.md#embedsession).

## `--format`

`--format=FMT` sets the report format of `check` and `lint`. `text`, the
default, prints `LEVEL: NAME: DETAIL`. `github` prints a GitHub Actions
workflow command per line, which annotates the store file in a pull request.
For the problem of the [`memo check`](#memo-check) example:

```console
$ memo check --format=github
::error file=/home/u/.config/agent-memos/go.memo,line=6,col=6,endColumn=18,title=memo import::example/go store/imports:6: imports example/team, which isn't loaded
```

## Exit codes

`memo` exits with these codes, 64 and 74 from `sysexits.h`:

| Code | Meaning |
|---|---|
| 0 | Success. `check` and `lint` found nothing. |
| 1 | `check`, `show injected` or `show excluded` found a problem, or `lint` a warning. `lsp` ended without a `shutdown` request. |
| 2 | The Go runtime ended `memo`: a crash, SIGQUIT or a signal while it ran as PID 1. |
| 64 | A usage error (`EX_USAGE`): unknown command, option or format, a `list` NAME with a character that attribute names don't allow, or a `dump` of a store `memo` doesn't ship. |
| 74 | An input or output error (`EX_IOERR`): a write to standard output failed, `hook` failed to read or write an event, or `mcp` failed to serve. A failed write exits 74 also when the command found a problem. |
| 130 | On Windows, Ctrl+C, Ctrl+Break or the end of its console session ended `memo`. |

`get` and `list` exit 0 also when their answer has report lines.

On other systems, SIGHUP, SIGINT or SIGTERM ends the injectors `memo` runs and
then `memo` itself by that signal, so a shell reports 129, 130 or 143. SIGQUIT
ends the injectors too, and then `memo` with a goroutine dump on standard error
and exit status 2. A `memo` started with SIGHUP or SIGINT ignored, as by `nohup`
or as a background job of a script, keeps ignoring it. SIGKILL can't be caught,
so a `memo` killed by it can leave injectors running and their directory
behind. A broken pipe ends `memo` by SIGPIPE (141).
