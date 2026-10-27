# Writing a store

This page builds the store `example/go` in the file
`~/.config/agent-memos/go.memo`. The file is in the txtar encoding: each
`-- NAME --` line starts an entry, and the entry name says what the entry
holds. The [txtar encoding](spec/encodings/txtar.md) defines every entry and
key.

## Create the file

Every store starts with a `store/properties` section that gives the version of
the specification and the name of the store:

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
  - embed:core
  - embed:agent
  - embed:facets
  - embed:interface
  - embed:memos
  - go.memo
```

`memo check` prints nothing while the store has no problems.

## Add a memo

A memo is the entries `SLUG/pragmas` and `SLUG/instructions`. The pragmas hold
the filters. A memo loads when any one of its filters covers the lookup.

```
-- errors/pragmas --
filter=topic=go activity={coding,reviewing}
-- errors/instructions --
Wrap errors with fmt.Errorf("...: %w", err).
```

`activity={coding,reviewing}` is satisfied by either value. A filter with
several constraints needs all of them.
[Filters](spec/memo.md#filters) defines the notation, and
[`pragmas`](spec/encodings/txtar.md#pragmas) the keys of the section.

```console
$ memo get -- 'topic=go activity=reviewing'
OK

SCOPE: topic=go activity={coding,reviewing}
Wrap errors with fmt.Errorf("...: %w", err).
```

## Document the values

An agent picks values from `memo list`, so document every attribute name and
value that a filter of the store uses. `store/docs` has one line per name or
value, with its documentation after ` # `:

```
-- store/docs --
topic=go           # Go code and its tooling
activity=coding    # Writing or changing code
activity=reviewing # Reviewing someone else's change
```

```console
$ memo list -- activity
OK

activity # The kind of work done within a topic, named so it fits any topic
activity=authoring # Text that tells its reader what to do: instructions, rules, prompts
activity=auditing # Checking existing work against its rules, without changing it unasked
activity=coding # Writing or changing code
activity=reviewing # Reviewing someone else's change
```

`topic` and `activity` themselves are documented by `embed:facets`.

## Order memos

Answers print memos in store order and file order, broader scopes first. The
pragmas `before` and `after` place one memo relative to another:

```
-- tests/pragmas --
filter=topic=go activity=coding
after=errors
-- tests/instructions --
Write table-driven tests with t.Run.
```

A memo of another store is named `ALIAS/SLUG`, with the alias from
`store/imports`. [Order](spec/memo.md#order) defines the order of an answer.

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
filter=topic=go module=github.com/example/api
-- api/instructions --
Run `make generate` after changing the OpenAPI spec.
```

`store/types` types `module`, since a store types every attribute it injects.
`store/values/dynamic` names the program per operating system: `unix` runs on
Linux and macOS. `store/bin/go-module` is a script that the injector runs. An
injector has 5 seconds and 1 MiB of output per stream; past either it fails
with the problem [`injector`](problems.md#injector).

In a checkout of the module, the `api` memo loads without the agent naming the
module:

```console
$ cd ~/src/api
$ memo get -- 'topic=go activity=coding'
OK

SCOPE: topic=go
Run `make generate` after changing the OpenAPI spec.

SCOPE: topic=go activity={coding,reviewing}
Wrap errors with fmt.Errorf("...: %w", err).

SCOPE: topic=go activity=coding
Write table-driven tests with t.Run.
```

Scopes show only the attributes the caller passes. [Injectors](spec/memo.md#injectors)
defines what an injector runs with and writes.

## The whole store

```
-- store/properties --
version=1.0
name=example/go
description=Conventions for Go code.
-- store/types --
module=string
-- store/docs --
topic=go                      # Go code and its tooling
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
filter=topic=go activity={coding,reviewing}
-- errors/instructions --
Wrap errors with fmt.Errorf("...: %w", err).
-- tests/pragmas --
filter=topic=go activity=coding
after=errors
-- tests/instructions --
Write table-driven tests with t.Run.
-- api/pragmas --
filter=topic=go module=github.com/example/api
-- api/instructions --
Run `make generate` after changing the OpenAPI spec.
```

## Check before committing

Run `memo check` and `memo lint` before you commit a store. `memo check` prints
the [problems](problems.md) and `memo lint` the likely mistakes. Each line names
its store:

```console
$ memo check
$ memo lint | grep example/go
```

In CI, `--format=github` annotates the store file in the pull request
([`--format`](cli.md#-format)).
