# Command line

`memo` answers lookups, checks stores and serves the MCP and language server
protocols. The examples on this page use the config of [Config](config.md) and
the store `example/go` of [Writing a store](writing-stores.md).

```
memo get [options] [--store=PATH]... [--] [NOTIFICATION]
memo list [options] [--store=PATH]... [--] [NAME]
memo check [options] [--store=PATH]... [--format=FMT]
memo lint [options] [--store=PATH]... [--format=FMT]
memo mcp [options] [--store=PATH]...
memo lsp [options] [--store=PATH]...
memo dump STORE
memo -h | --help
```

Every command but `dump` loads the stores of the config file. The options
[`--store`](config.md#-store) and `--config` pick other stores
([Config](config.md)).

## `memo get`

`memo get` prints the memos that cover a notification: the lookup
`memo:get:N`, with N as one argument. Put `--` before it, since a notification
can start with `-`.

```console
$ memo get -- 'topic=go activity=coding'
OK

SCOPE: topic=go activity={coding,reviewing}
Wrap errors with fmt.Errorf("...: %w", err).

SCOPE: topic=go activity=coding
Write table-driven tests with t.Run.
```

The answer opens with its report lines, or `OK` when there are none. Each
`SCOPE:` line applies to the blocks below it.
[Output](spec/memo.md#output) in the specification defines the answer.

A malformed attribute is omitted and reported in a `MALFORMED:` line:

```console
$ memo get -- 'topic=go activity==coding'
MALFORMED: syntax: activity==coding
```

## `memo list`

`memo list` prints the attribute names a caller can pass, with their
documentation: the lookup `memo:list`.

```console
$ memo list
OK

topic # A system, a tool or a kind of artifact the work is about
activity # The kind of work done within a topic, named so it fits any topic
```

With NAME it prints the values that filters name for NAME: the lookup
`memo:list:N`.

```console
$ memo list -- activity
OK

activity # The kind of work done within a topic, named so it fits any topic
activity=authoring # Text that tells its reader what to do: instructions, rules, prompts
activity=auditing # Checking existing work against its rules, without changing it unasked
activity=coding # Writing or changing code
activity=reviewing # Reviewing someone else's change
```

Attribute names that `memo` injects, such as `date` and `path`, aren't listed.
[Listings](spec/memo.md#listings) defines the lines and their comments.

## `memo check`

`memo check` prints the problems of the stores and of the values their
injectors write, one per line, and exits 1 when there are any. Here
`go.memo` imports the store `example/team`, which the config doesn't load:

```console
$ memo check
error: import: example/go store/imports:6: imports example/team, which isn't loaded
```

Each line is `error: PROBLEM: DETAIL`. [Problems](problems.md) lists every
problem name.

## `memo lint`

`memo lint` prints likely mistakes in the stores, one per line, and exits 1
when there are any. A likely mistake is valid but probably unintended.

```console
$ memo lint --store=embed:facets --store=go.memo
warning: undocumented: memo/facets facets:12: no loaded store documents topic=memo
```

Each line is `warning: NAME: DETAIL`. [Linting](spec/memo.md#linting) and
[txtar Linting](spec/encodings/txtar.md#linting) list the cases. Over the
built-in default stores, `memo lint` reports `unused-documentation` for the
injected attribute names, since no filter of those stores uses them.

## `memo mcp`

`memo mcp` serves lookups and store editing over the Model Context Protocol on
standard input and output. [MCP](mcp.md) describes its tools.

```console
$ memo mcp
```

## `memo lsp`

`memo lsp` serves a language server for store files on standard input and
output. [Editors](editors.md) sets it up in an editor.

```console
$ memo lsp
```

## `memo dump`

`memo dump embed:NAME` prints the source of an embedded store. Use it to start
a store file that replaces an embedded store:

```console
$ memo dump embed:facets > ~/.config/agent-memos/facets.memo
```

## `--format`

`--format=FMT` sets the report format of `check` and `lint`. `text`, the
default, prints `LEVEL: NAME: DETAIL`. `github` prints a GitHub Actions
workflow command per line, which annotates the store file in a pull request.
For the problem above:

```console
$ memo check --format=github
::error file=/home/u/.config/agent-memos/go.memo,line=6,col=6,endColumn=18,title=memo import::example/go store/imports:6: imports example/team, which isn't loaded
```

## Exit codes

`memo` exits with the codes of `sysexits.h`:

| Code | Meaning |
|---|---|
| 0 | Success. `check` and `lint` found nothing. |
| 1 | `check` found a problem, or `lint` a likely mistake. |
| 64 | A usage error (`EX_USAGE`): unknown command, option or format, a `list` NAME that isn't an attribute name, or a `dump` of a store `memo` doesn't ship. |
| 74 | `mcp` or `lsp` failed to serve (`EX_IOERR`). |

`get` and `list` exit 0 when their answer has report lines, since the answer
carries them.
