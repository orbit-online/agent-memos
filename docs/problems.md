# Problems

A problem is a fault that `memo` finds in the stores, the config or a call.
`memo` omits the faulty part and answers from the rest. It reports the problem
by its name. [`memo check`](cli.md#memo-check) prints each problem as
`error: NAME: DETAIL`. An answer prints it as `BROKEN: NAME: DETAIL`, above the
memos. With the `go.memo` of [`import`](#import):

```console
$ memo check --store=go.memo
error: import: example/go store/imports:5: imports example/team, which isn't loaded
$ memo get --store=go.memo -- 'language=golang'
BROKEN: import: example/go store/imports:5: imports example/team, which isn't loaded
```

The detail names the store, the entry and the line of the fault. The examples
below show a store file `go.memo` and the output of `memo check`, or, for a
warning, the line that `memo lint` prints for it. Under each store problem, the first paragraph is the
rule from the problem tables of the specification.

## Store problems

These problems are defined by [Store problems](../spec/memo.md#store-problems)
and, for txtar files, [Problems](../spec/encodings/txtar.md#problems).

### `store`

<!-- generated: problem -->

```
-- store/properties --
version=1.0
name=example/go
colour=blue
```

```
error: store: example/go store/properties:4: unknown key colour
```

### `duplicate-store`

<!-- generated: problem -->

With `go-old.memo` and `go.memo` both named `example/go`:

```console
$ memo check --store=go-old.memo --store=go.memo
error: duplicate-store: go-old.memo store/properties:1: store example/go is loaded again later, from go.memo
```

### `pragmas`

<!-- generated: problem -->

```
-- store/properties --
version=1.0
name=example/go
-- errors/pragmas --
filter=language=golang activity==coding
-- errors/instructions --
Wrap errors with fmt.Errorf("...: %w", err).
```

```
error: pragmas: example/go errors/pragmas:5: filter: unknown operator == at byte 18
```

### `property`

<!-- generated: problem -->

```
-- store/properties --
version=1.0
name=example/go
-- errors/annotations --
reason=Callers need the context.
-- errors/pragmas --
filter=language=golang activity=coding
-- errors/instructions --
Wrap errors with fmt.Errorf("...: %w", err).
```

```
error: property: example/go errors/annotations:5: unknown annotation reason
```

### `import`

<!-- generated: problem -->

```
-- store/properties --
version=1.0
name=example/go
-- store/imports --
team=example/team
```

```
error: import: example/go store/imports:5: imports example/team, which isn't loaded
```

### `unknown-type`

<!-- generated: problem -->

```
-- store/properties --
version=1.0
name=example/go
-- store/types --
module=strin
```

```
error: unknown-type: example/go store/types:5 module: strin isn't a type
```

### `untyped`

<!-- generated: problem -->

```
-- store/properties --
version=1.0
name=example/go
-- store/values/static --
module=github.com/example/api
```

```
error: untyped: example/go store/values/static:5: a static value of module, which the store doesn't type
```

### `retyped`

<!-- generated: problem -->

With `go.memo` typing `priority=number` and `team.memo` after it:

```
-- store/properties --
version=1.0
name=example/team
-- store/types --
priority=string
```

```console
$ memo check --store=go.memo --store=team.memo
error: retyped: example/team store/types:5: priority is string, but number in example/go
```

### `redocumented`

<!-- generated: problem -->

With `go.memo` documenting `language=golang # The Go programming language` and
`team.memo` after it:

```
-- store/properties --
version=1.0
name=example/team
-- store/docs --
language=golang # Go
```

```console
$ memo check --store=go.memo --store=team.memo
error: redocumented: example/team store/docs:5: documents language=golang differently from example/go
```

### `injector`

<!-- generated: problem -->

The script writes a line without `=`:

```
-- store/properties --
version=1.0
name=example/go
-- store/types --
module=string
-- store/values/dynamic --
unix=go-module
-- store/bin/go-module --
#!/bin/sh
echo module
```

```
error: injector: example/go store/values/dynamic:7 unix: module
```

When the system refuses to start a program of the store with a permission
error, the detail adds a hint: the directory under which `memo` wrote the
programs, which may be mounted `noexec`, and the variable that chose it
(`XDG_RUNTIME_DIR`, or `TMPDIR` and on Windows `TMP`). Point that variable at a
directory that allows running programs.

### `refused`

<!-- generated: problem -->

`memo` runs every injector, so it reports no `refused` problem.

### `cycle`

<!-- generated: problem -->

```
-- store/properties --
version=1.0
name=example/go
-- errors/pragmas --
filter=language=golang
before=tests
-- errors/instructions --
Wrap errors.
-- tests/pragmas --
filter=language=golang
before=errors
-- tests/instructions --
Write table-driven tests.
```

```
error: cycle: example/go errors/pragmas:4: example/go errors, example/go tests
```

### `version`

<!-- generated: problem -->

```
-- store/properties --
version=2
name=example/go
```

```
error: version: example/go store/properties:2: malformed version 2
```

A file without `store/properties`:

```
-- errors/instructions --
Wrap errors.
```

```
error: version: go.memo: no store/properties section
```

### `utf-8`

<!-- generated: problem -->

```
error: utf-8: go.memo: not UTF-8
```

### `entry`

<!-- generated: problem -->

```
-- store/properties --
version=1.0
name=example/go
-- errors/filters --
language=golang
```

```
error: entry: example/go errors/filters:4: names no section
```

### `duplicate-entry`

<!-- generated: problem -->

```
-- store/properties --
version=1.0
name=example/go
-- errors/instructions --
Wrap errors.
-- errors/instructions --
Wrap errors with %w.
```

```
error: duplicate-entry: example/go errors/instructions:6: entry appears more than once
```

### `duplicate-property`

<!-- generated: problem -->

```
-- store/properties --
version=1.0
name=example/go
name=example/golang
```

```
error: duplicate-property: example/golang store/properties:3: name is stated more than once
```

## Problems of a call

These problems depend on the call as well as the stores.

### `home`

A `path` value starting with the element `~` (`~` or `~/...`) can't be expanded
because the home directory is missing or doesn't fit `path`: it isn't absolute,
or, without the slashes after the last element, has an empty, `.` or `..`
element (`//` has an empty one). A root such as `/` or, on Windows, `C:/` fits. Filters with such a value cover no notification
([`path`](../spec/memo.md#path)). A value such as `~foo` starts with the
element `~foo`, so it is relative ([`relative-path`](#relative-path)). Each
filter, static value, injected value or attribute with such a value is a
problem of its own.

With this `go.memo`:

```
-- store/properties --
version=1.0
name=example/go
-- errors/pragmas --
filter=language=golang path=~/src/api/**
```

```console
$ HOME= memo check --config=/home/u/.config/agent-memos/config.yaml
error: home: example/go errors/pragmas:5: filter language=golang path=~/src/api/** can't expand ~: no home directory
```

### `relative-path`

A relative `path` value leads nowhere: its store wasn't found in a directory,
as an embedded store isn't, or a `..` leads above `/`. Filters with such a
value cover no notification, and a static value with one satisfies no
constraint ([`path`](../spec/memo.md#path)). Each filter or static value with
such a value is a problem of its own.

With this store in `/home/u/.config/agent-memos/go.memo`:

```
-- store/properties --
version=1.0
name=example/go
-- errors/pragmas --
filter=language=golang path=../../../../../src/**
```

```console
$ memo check
error: relative-path: example/go errors/pragmas:5: filter language=golang path=../../../../../src/** leads nowhere: a .. goes above the root
```

### `injected`

An injected attribute, from an injector or a static value, is malformed: it
doesn't fit the type of its attribute name. `memo` omits the attribute
([Notifications](../spec/memo.md#notifications)).

```
-- store/properties --
version=1.0
name=example/go
-- store/types --
priority=number
-- store/values/static --
priority=high
```

```
error: injected: example/go store/values/static:7: priority=high doesn't fit the type number
```

### `overlap-limit`

The check whether a filter overlaps the injected attributes of a call exceeded
its limit. A `list` answer omits the values of that filter
([Overlaps](../spec/memo.md#overlaps)).

The detail names the memo and the filter:

```
BROKEN: overlap-limit: example/go errors: can't decide whether filter FILTER overlaps
```

### `transport`

The transport of the call can't carry a byte of the answer. MCP carries only
valid UTF-8, and a store directory can bring other bytes into a scope or a
listing line through a relative `path` value. The answer leaves out the memo or
the listing line ([Transport](../spec/memo.md#transport)). The command line
carries every byte.

The detail names the memo or the listing line. In it, MCP shows a byte that
isn't valid UTF-8 as `�` (U+FFFD):

```
BROKEN: transport: example/go errors: can't transmit the block
BROKEN: transport: can't transmit the listing line path=/home/u/d�/src/**
```

### `mcp-meta`

The JSON that `MEMO_MCP_META` would hold for a call through MCP is more than
32752 bytes. The injectors of the call run without `MEMO_MCP_META` ([Injectors
over MCP](mcp.md#injectors-over-mcp)). Every tool that runs injectors reports
it, except `check` for one store.

```
BROKEN: mcp-meta: MEMO_MCP_META would be 140008 bytes, above the limit of 32752 bytes: injectors run without it
```

## Problems of the config

### `config`

The config file can't be read or parsed, has an unknown key or a malformed glob,
or has an entry `~` or one starting with `~/` while there is no home directory.
`memo` loads no store ([Config](config.md)).

Here the key `stores` is misspelt:

```console
$ memo check
error: config: /home/u/.config/agent-memos/config.yaml: Malformed config: line 2: unknown key store; a config has $schema and stores
```

### `read`

A store file can't be read, or an `embed:NAME` names no store that `memo`
ships. `memo` omits the store.

```console
$ memo check --store=missing.memo
error: read: missing.memo: no such file or directory
```

## Problems from injectors

An injector can report a problem of its own by writing `NAME=PROBLEM DETAIL`
to standard error. The problem is named PROBLEM
([Injectors 5](../spec/memo.md#injectors)). This script reports `offline`:

```
-- store/values/dynamic --
unix=go-module
-- store/bin/go-module --
#!/bin/sh
echo 'module=offline reason' >&2
```

```
error: offline: example/go module: reason
```

## Warnings

A **warning** is something in the stores that is valid but likely unintended.
`memo lint` prints each as `warning: NAME: DETAIL`, and a `lint-ignore`
comment ignores an intended one ([`memo lint`](cli.md#memo-lint)). Most
warnings are cases of [Linting](../spec/memo.md#linting) and [txtar
Linting](../spec/encodings/txtar.md#linting). [`overlap-limit`](#overlap-limit) is a
warning too, for a filter in a store. Each example shows its warning's line;
`memo lint` can print other warnings for the same file.

### `no-filter`

A memo has no filter, so it covers no notification and never loads.

```
-- store/properties --
version=1.0
name=example/go
-- tests/instructions --
Write table-driven tests with t.Run.
```

```
warning: no-filter: example/go tests/instructions:4 tests: the memo has no filter, so it never matches
```

### `empty`

The instructions of a memo are empty or only spaces, tabs and line breaks, so
the memo is absent ([Absent memos](../spec/memo.md#absent-memos)) and never prints.

```
-- store/properties --
version=1.0
name=example/go
-- tests/instructions --
```

```
warning: empty: example/go tests/instructions:4 tests: the memo's instructions are empty, so it is absent
```

### `dangling-reference`

A memo's `before` or `after` pragma names a memo that doesn't exist or is
[absent](../spec/memo.md#absent-memos). The pragmas of a memo that is absent
itself take no effect, so they aren't checked.

```
-- store/properties --
version=1.0
name=example/go
-- tests/pragmas --
after=errors
-- tests/instructions --
Write table-driven tests with t.Run.
```

```
warning: dangling-reference: example/go tests:5: errors resolves to no memo
```

### `circular-reference`

A memo's `before` or `after` pragma names the memo itself.

```
-- store/properties --
version=1.0
name=example/go
-- tests/pragmas --
after=tests
-- tests/instructions --
Write table-driven tests with t.Run.
```

```
warning: circular-reference: example/go tests:5: tests refers to the memo itself
```

### `empty-documentation`

A `store/docs` line documents an attribute name or value with nothing after
the `#`.

```
-- store/properties --
version=1.0
name=example/go
-- store/docs --
language=golang #
```

```
warning: empty-documentation: example/go store/docs:5 language=golang: the documentation is empty
```

### `unused-documentation`

A store documents an attribute name or value that no loaded filter uses. A
store that types the attribute name is exempt.

```
-- store/properties --
version=1.0
name=example/go
-- store/docs --
activity=testing # Writing or running tests
```

```
warning: unused-documentation: example/go store/docs:5 activity=testing: no loaded filter uses it
```

### `undocumented`

A filter uses an attribute name that no loaded store documents.

```
-- store/properties --
version=1.0
name=example/go
-- tests/pragmas --
filter=kind=unit
-- tests/instructions --
Write table-driven tests with t.Run.
```

```
warning: undocumented: example/go tests:5: no loaded store documents kind
```

`memo lint` reports each such name once, at the first filter in store
order that uses it, so a `lint-ignore` for it goes there. It skips names that
start with `@`, which a store can't document.

### `unfit-documentation`

A store documents a value that would be a problem as the value of an `=`
constraint on its attribute name, such as a glob for a `version` name.

```
-- store/properties --
version=1.0
name=example/go
-- store/types --
go=version
-- store/docs --
go=1.* # Go 1
```

```
warning: unfit-documentation: example/go store/docs:7 go=1.*: as the value of an = constraint: glob in a version value
```

### `unclaimed-documentation`

A store documents an attribute name, or a value of it, and neither that store
nor any store before it types the name. Type the name in the store that
documents it.

```
-- store/properties --
version=1.0
name=example/go
-- store/docs --
module # The Go module of the working directory
```

```
warning: unclaimed-documentation: example/go store/docs:5 module: no store up to this one types module
```

### `version-mismatch`

A store's version is older than the version of a store it imports. `memo`
supports only version 1.0 so far, so the versions here are made up:

```
-- store/properties --
version=1.0
name=example/go
-- store/imports --
team=example/team
```

```
warning: version-mismatch: example/go store/imports:5: version 1.0 is older than example/team's 1.1
```

### `unused-injector`

A store has a `default` injector beside `windows` and `unix` ones, which leave
no operating system for it.

```
-- store/properties --
version=1.0
name=example/go
-- store/types --
module=string
-- store/values/dynamic --
unix=go-module
windows=go-module
default=go-module
-- store/bin/go-module --
#!/bin/sh
go list -m 2>/dev/null | sed 's/^/module=/'
exit 0
```

```
warning: unused-injector: example/go store/values/dynamic:9 default: windows and unix leave no operating system to default
```

### `bad-version`

A `version` value, in a filter, documentation or a static value, has a release
component that doesn't start with a digit.

```
-- store/properties --
version=1.0
name=example/go
-- store/types --
go=version
-- store/docs --
go=v1.22 # Go 1.22
```

```
warning: bad-version: example/go store/docs:7 go=v1.22: a release component of version v1.22 doesn't start with a digit
```

### `unsatisfiable`

A filter can't be satisfied by any notification, such as `topic=x topic=y`.

```
-- store/properties --
version=1.0
name=example/go
-- tests/pragmas --
filter=language=golang language=rust
-- tests/instructions --
Write table-driven tests with t.Run.
```

```
warning: unsatisfiable: example/go tests:5: filter language=golang language=rust can't be satisfied
```

### `unknown-lookup`

A lookup in a memo's instructions names an attribute name that no loaded
filter constrains, so it can't find anything.

```
-- store/properties --
version=1.0
name=example/go
-- tests/instructions --
See `memo:list:editor`.
```

```
warning: unknown-lookup: example/go tests:5: no loaded filter constrains editor
```

### `blank-line`

A blank line in a key-value section.

```
-- store/properties --
version=1.0

name=example/go
```

```
warning: blank-line: example/go store/properties:3: a blank line in a key-value section
```

### `scattered-memo`

The entries of a memo are not next to each other in the file.

```
-- store/properties --
version=1.0
name=example/go
-- tests/pragmas --
filter=language=golang activity=coding
-- errors/instructions --
Wrap errors with fmt.Errorf("...: %w", err).
-- tests/instructions --
Write table-driven tests with t.Run.
```

```
warning: scattered-memo: example/go tests/instructions:8: the entries of memo tests are not adjacent
```

### `bom`

The file starts with a byte order mark.

```
warning: bom: example/go:1: the file starts with a byte order mark
```

With the mark right before `-- store/properties --`, that line is no
marker line, so the store doesn't load ([`version`](#version)). `memo lint`
still reports the mark, and names the store by its file:

```
warning: bom: go.memo:1: the file starts with a byte order mark
```

### `unused-ignore`

A `lint-ignore` comment names no warning, a warning that doesn't exist, or a
warning that doesn't occur where the comment applies and isn't followed by
`?`. No comment ignores `unused-ignore`.

```
-- store/properties --
version=1.0
name=example/go
-- tests/pragmas --
# lint-ignore-memo no-filter
filter=language=golang activity=coding
-- tests/instructions --
Write table-driven tests with t.Run.
```

```
warning: unused-ignore: example/go tests/pragmas:5: lint-ignore-memo no-filter ignores no warning
```
