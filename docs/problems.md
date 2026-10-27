# Problems

A problem is a fault that `memo` finds in the stores, the config or a call.
`memo` omits the faulty part and answers from the rest. It reports the problem
by its name. [`memo check`](cli.md#memo-check) prints each problem as
`error: NAME: DETAIL`. An answer prints it as `BROKEN: NAME: DETAIL`, above the
memos:

```console
$ memo check --store=go.memo
error: import: example/go store/imports:5: imports example/team, which isn't loaded
$ memo get --store=go.memo -- 'topic=go'
BROKEN: import: example/go store/imports:5: imports example/team, which isn't loaded
```

The detail names the store, the entry and the line of the fault. The examples
below show a store file `go.memo` and the output of `memo check`. Under each
store problem, the first paragraph is the rule from the problem tables of the
specification.

## Store problems

These problems are defined by [Store problems](spec/memo.md#store-problems)
and, for txtar files, [Problems](spec/encodings/txtar.md#problems).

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
error: duplicate-store: go-old.memo store/properties:1: store example/go is loaded again later
```

### `pragmas`

<!-- generated: problem -->

```
-- store/properties --
version=1.0
name=example/go
-- errors/pragmas --
filter=topic=go activity==coding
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
filter=topic=go activity=coding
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

With `go.memo` documenting `topic=go # Go code and its tooling` and
`team.memo` after it:

```
-- store/properties --
version=1.0
name=example/team
-- store/docs --
topic=go # The Go language
```

```console
$ memo check --store=go.memo --store=team.memo
error: redocumented: example/team store/docs:5: documents topic=go differently from example/go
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
filter=topic=go
before=tests
-- errors/instructions --
Wrap errors.
-- tests/pragmas --
filter=topic=go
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
topic=go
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

A `~` in a `path` value can't be expanded because the home directory is missing
or isn't an absolute path. Filters with such a value cover no notification
([`path`](spec/memo.md#path)). With this memo in `go.memo`:

```
-- errors/pragmas --
filter=topic=go path=~/src/api/**
```

```console
$ HOME= memo check
error: home: the home directory  can't expand ~
```

### `injected`

An injected or static attribute is malformed: it doesn't fit the type of its
attribute name. `memo` omits the attribute
([Notifications](spec/memo.md#notifications)).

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
error: injected: example/go priority=high
```

### `overlaps`

The check whether a filter overlaps the injected attributes of a call exceeded
its limit. A `list` answer omits the values of that filter
([Overlaps](spec/memo.md#overlaps)). The detail names the memo and the filter:

```
BROKEN: overlaps: example/go errors: can't decide whether filter FILTER overlaps
```

## Problems of the config

### `config`

The config file can't be read or parsed, or has an unknown key. `memo` loads no
store ([Config](config.md)).

```console
$ memo check
error: config: /home/u/.config/agent-memos/config.yaml: Malformed config: yaml: unmarshal errors:\n  line 1: field store not found in type transport.Config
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
([Injectors 5](spec/memo.md#injectors)). This script reports `offline`:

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

[`memo lint`](cli.md#memo-lint) prints warnings as `warning: NAME: DETAIL`: what
is valid but likely unintended. A `lint-ignore` comment ignores a warning that
is intended ([`memo lint`](cli.md#memo-lint)). Most warnings are cases of
[Linting](spec/memo.md#linting) and [txtar Linting](spec/encodings/txtar.md#linting).
[`overlaps`](#overlaps) is a warning too, for a filter in a store.

### `no-filter`

A memo has no filter, so it covers no notification and never loads.

### `empty`

A memo's instructions make it absent ([Absent memos](spec/memo.md#absent-memos)),
so it never prints.

### `dangling-reference`

A memo's `before` or `after` pragma names a memo that doesn't exist.

### `self-reference`

A memo's `before` or `after` pragma names the memo itself.

### `empty-documentation`

A `store/docs` line documents an attribute name or value with nothing after
the `#`.

### `unused-documentation`

A store documents an attribute name or value that no loaded filter uses. A
store that types the attribute name is exempt: its documentation is for the
stores that filter on it.

### `undocumented`

A filter uses an attribute name or value that no loaded store documents.

### `unfit-documentation`

A store documents a value that would be a problem as the value of an `=`
constraint on its attribute name, such as a glob for a `version` name.

### `unclaimed-documentation`

A store documents an attribute name, or a value of it, that neither it nor a
store before it types. A later store that types the name differently doesn't
clear that documentation, so the store that documents a name types it too.

### `older-than-import`

A store's version is older than the version of a store it imports.

### `unused-injector`

A store has a `default` injector beside `windows` and `unix` ones, which leave
no operating system for it.

### `version-release`

A `version` value, in a filter, documentation or a static value, has a release
component that doesn't start with a digit.

### `unsatisfiable`

A filter can't be satisfied by any notification, such as `topic=x topic=y`.

### `unknown-lookup`

A lookup in a memo's instructions names an attribute name that no loaded
filter constrains, so it can't find anything.

### `blank-line`

A blank line in a key-value section.

### `scattered-memo`

The entries of a memo are not next to each other in the file.

### `bom`

The file starts with a byte order mark.

### `unused-ignore`

A `lint-ignore` comment names a warning that doesn't exist, or ignores nothing
where it is.
