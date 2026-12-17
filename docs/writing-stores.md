# Writing a store

This page builds the store `example/go` in the file
`~/.config/agent-memos/go.memo`. The file is in the txtar encoding. A line
`-- NAME --` starts the entry NAME, such as `store/properties` or
`errors/instructions`. The [txtar encoding](../spec/encodings/txtar.md) defines
every entry and key.

## Create the file

Every store has a `store/properties` section with the version of the
specification and the name of the store:

```
-- store/properties --
version=1.0
name=example/go
description=Conventions for Go code.
```

Add the file to the `stores` list of the [config](config.md), after the
embedded stores:

```yaml
stores:
  - embed:base
  - embed:agent
  - embed:session
  - embed:facets
  - embed:usage
  - embed:memos
  - embed:conventions
  - embed:docs
  - go.memo
```

`memo check` prints nothing while the store has no problems.

## Add a memo

A memo consists of the entries `SLUG/pragmas` and `SLUG/instructions`. The
pragmas hold the filters. A memo loads when any one of its filters covers the notification of the lookup.

```
-- errors/pragmas --
filter=language=golang activity={coding,reviewing}
-- errors/instructions --
Wrap errors with fmt.Errorf("...: %w", err).
```

`activity={coding,reviewing}` is satisfied by either value. Every constraint of
a filter has to be satisfied. [Filters](../spec/memo.md#filters) defines the
notation. [`pragmas`](../spec/encodings/txtar.md#pragmas) defines the keys of the
section.

```console
$ memo get -- 'language=golang activity=reviewing'
OK

SCOPE: language=golang activity={coding,reviewing}
Wrap errors with fmt.Errorf("...: %w", err).
```

## Document the values

An agent picks names and values from `memo list`, so document every attribute
name that a filter of the store uses, and the values an agent could mistake
for one another. `store/docs` has one line per name or value, with its
documentation after ` # `:

```
-- store/docs --
language=golang    # The Go programming language
activity=coding    # Writing or changing code
activity=reviewing # Reviewing someone else's change
```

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

`topic`, `activity`, `aspect`, `component` and `language` themselves are
documented by `embed:facets`.

## Choose attribute names

Before adding an attribute name, look for one that exists. `memo list` prints
the names the loaded stores use, and the [embedded stores](stores.md) type and
document the common ones, such as `path`, `os`, `agent` and `model.version`. A
name that another store already uses for the same thing keeps the two stores
comparable.

A new name follows the conventions of
[`embed:conventions`](stores.md#embedconventions):

- A name that narrows another adds a part after a dot: `model.version` narrows
  `model`.
- A property that holds several members at once is one `boolean` name per
  member, such as `capability.shell`. A filter can then ask for a member that is
  missing (`capability.shell=false`), which no operator does for an attribute
  that repeats.
- A name that describes what the work is about, a facet such as `topic` or
  `activity`, has the type `string`. Its values are categories, which have no
  order.

## Order memos

An answer orders memos by scope, broader scopes first, then in store order.
Within a store, memos are ordered by the position of their `instructions`
entries. The pragmas `before` and `after` place one memo relative to another:

```
-- tests/pragmas --
filter=language=golang activity=coding
after=errors
-- tests/instructions --
Write table-driven tests with t.Run.
```

`errors` comes first here already, since its scope is broader. `after=errors`
keeps `tests` after `errors` also when their filters change.

In a store that imports `example/team` as `team`, `after=team/errors` names
the memo `errors` of `example/team`:

```
-- store/imports --
team=example/team
```

[Order](../spec/memo.md#order) defines the order of an answer.

## Inject an attribute

A store can add attributes to every lookup through an injector: a program whose
output lines are attributes. This one injects the Go module of the working
directory:

```
-- store/types --
module=string
-- store/docs --
module                        # The Go module of the working directory
module=github.com/example/api # The API server
-- store/values/dynamic --
unix=go-module
-- store/bin/go-module --
#!/bin/sh
go list -m 2>/dev/null | sed 's/^/module=/'
exit 0
-- api/pragmas --
filter=language=golang module=github.com/example/api
-- api/instructions --
Run `make generate` after changing the OpenAPI spec.
```

`store/types` types `module`. A store has to type every attribute name it
injects ([`untyped`](problems.md#untyped)). `store/values/dynamic` names the
program per operating system. The injector `unix` runs on every operating
system but Windows. `store/bin/go-module` is the program the injector runs.
`memo` writes the programs of the store to a new directory for each run and
passes that path as `MEMO_BIN`. The directory lies under `XDG_RUNTIME_DIR` when
that variable holds an absolute path where `memo` can create it, and under the
temporary directory (`TMPDIR`, `TMP` on Windows) otherwise. `memo` gives an
injector 5 seconds (60 on Windows, where PowerShell can be slow to start the
first time on a slow disk) and 1 MiB of output per stream. An injector that
exceeds either fails with the problem [`injector`](problems.md#injector). `memo`
leaves running what an injector starts in the background, and removes the
directory of `MEMO_BIN` when the injector ends. A program started in the background has to
redirect its output: `memo` waits one second for the output of the injector to
close.

On Windows, write an injector so that PowerShell has no command to look up.
A cmdlet that PowerShell has to find first, such as `Get-Date`, `Join-Path` or
`Get-CimInstance`, can cost more than ten seconds on each start on a machine
where Windows PowerShell has no complete module cache, and an injector ends too
soon to write one. Call .NET types (`[DateTime]::Now`, `[wmisearcher]`), or put
the module in front of the cmdlet
(`Microsoft.PowerShell.Utility\ConvertFrom-Json`). A module that PowerShell has
to load for the call, such as `CimCmdlets`, costs as much with its name in
front. Pass `[Globalization.CultureInfo]::InvariantCulture` when formatting a
date: without it the date follows the calendar of the Windows locale.

In a checkout of the module, the `api` memo loads without the agent naming the
module:

```console
$ cd ~/src/api
$ memo get -- 'language=golang activity=coding'
OK

SCOPE: language=golang activity={coding,reviewing}
Wrap errors with fmt.Errorf("...: %w", err).

SCOPE: language=golang activity=coding
Write table-driven tests with t.Run.

SCOPE: language=golang module=github.com/example/api
Run `make generate` after changing the OpenAPI spec.
```

The scope shows `module`, so the reader sees why the memo loads. An injector
whose attribute is the same on every call of a reader, such as the operating
system, can leave it out of scopes: it writes `UNSCOPED:` and the attribute
names on a line of its own, `UNSCOPED: os`. Static values never appear in a
scope. [Injectors](../spec/memo.md#injectors) defines the environment and the
output of an injector.

## The whole store

```
-- store/properties --
version=1.0
name=example/go
description=Conventions for Go code.
-- store/types --
module=string
-- store/docs --
language=golang               # The Go programming language
activity=coding               # Writing or changing code
activity=reviewing            # Reviewing someone else's change
module                        # The Go module of the working directory
module=github.com/example/api # The API server
-- store/values/dynamic --
unix=go-module
-- store/bin/go-module --
#!/bin/sh
go list -m 2>/dev/null | sed 's/^/module=/'
exit 0
-- errors/pragmas --
filter=language=golang activity={coding,reviewing}
-- errors/instructions --
Wrap errors with fmt.Errorf("...: %w", err).
-- tests/pragmas --
filter=language=golang activity=coding
after=errors
-- tests/instructions --
Write table-driven tests with t.Run.
-- api/pragmas --
filter=language=golang module=github.com/example/api
-- api/instructions --
Run `make generate` after changing the OpenAPI spec.
```

## Check before committing

Run `memo check` and `memo lint` before you commit a store. `memo check` prints
the [problems](problems.md). `memo lint` prints the warnings, those of the
embedded stores included, so filter its output by the store name:

```console
$ memo check
$ memo lint | grep example/go
```

A `lint-ignore` comment in the store ignores an intended warning ([`memo lint`](cli.md#memo-lint)).

In CI, `--format=github` annotates the store file in the pull request
([`--format`](cli.md#--format)), and the [GitHub action](action.md) runs both
checks.
