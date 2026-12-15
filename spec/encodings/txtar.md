# memo txtar encoding

Version 1.0 of the memo specification ([Versions](#versions)). This spec is
normative: an implementation that disagrees with it is wrong. A rule is stated
in the indicative. The word "may" grants a permission. Text labelled Informative
states no requirement. A word set in bold is defined there and has that meaning
throughout this spec.

This spec is an encoding of the store model ([Store
model](../memo.md#store-model)): it specifies how a store is stored in a txtar
file. Words the memo specification ([memo.md](../memo.md)) defines have the same
meaning in this spec.

## Model

- **File**: one store. A file name has no meaning, its extension included.
- **Entry**: a named part of a file ([Layout](#layout)).
- **Section**: an entry that contains one group of the properties of the store
  or of a memo ([Store sections](#store-sections), [Memo
  sections](#memo-sections)). Each program has an entry of its own
  ([`store/bin/NAME`](#storebinname)). Every section but `store/properties` is
  optional.

| Store model | File format |
|---|---|
| version | `store/properties` section, `version` |
| name, description | `store/properties` section, `name`, `description` |
| imports | `store/imports` section |
| types | `store/types` section |
| documentation | `store/docs` section |
| static values | `store/values/static` section |
| injectors | `store/values/dynamic` section |
| programs | `store/bin/NAME` entries |
| a memo | the entries `SLUG/SECTION` |
| pragmas | `SLUG/pragmas` |
| annotations | `SLUG/annotations` |
| instructions | `SLUG/instructions` |
| extension properties | `@` keys in any key-value section |
| memo order | the order of `instructions` entries ([Memo order](#memo-order)) |

## Design goal

This format is for people and AI models to read and edit stores, and for git to
track them. Every choice in it puts as little syntax as possible around the text
that matters.

## Versions

This encoding changes only with a version of the memo specification
([Versions](../memo.md#versions)). Two versions give a file the same meaning
when it encodes the same store, with the same problems.

## Layout

A file is UTF-8. A file that isn't valid UTF-8 is a `utf-8` problem
([Problems](#problems)). Everywhere in a file, lines end in a line ending
([store model, Store terminology](../memo.md#store-terminology)), read as a line
feed.

A file is a txtar archive. The rules below conform to the
[`txtar`](https://pkg.go.dev/golang.org/x/tools@v0.53.0/txtar) package at
v0.53.0.

1. A **marker line** starts with `-- `, ends with ` --`, and has text between
   the two. That text, with leading and trailing white space (characters with
   Unicode's White_Space property) removed, is the name of the entry. If nothing
   remains, the line is not a marker line.
2. An entry starts at its marker line and runs to the next marker line or the
   end of the file. The lines in between are its content.
3. Text before the first marker line is the comment of the file. An
   implementation ignores it, except for lint directives ([Linting](#linting)).
4. A file that doesn't end in a line feed is read as if it did.

### Entry names

1. An entry name is a sequence of elements separated by `/`. No element is
   empty, `.` or `..`, so an entry name never starts or ends with `/`.
2. An entry name appears at most once in a file. Two entry names are the same
   when their bytes are. When an entry name appears more than once, the
   implementation uses the last entry. Earlier entries with that name are not
   checked.
3. An entry with any element that starts with `@` (0x40) is reserved for
   extensions. An implementation ignores it beyond [Entry names 1 and
   2](#entry-names), unless an extension it supports defines it.
4. An entry whose first element is `store` contains properties of the store.
   Every other entry named `SLUG/SECTION` contains properties of the memo SLUG.
5. Every other entry is a problem unless this spec defines it.
6. Beyond the rules of [store model, Slug](../memo.md#slug), a slug neither
   starts nor ends with white space as in [Layout 1](#layout).

Entries may appear in any order.

## Syntaxes

Every section but [`store/docs`](#storedocs) uses one of two syntaxes:
**key-value** or **free-form**.

### Key-value

A key-value section has one `KEY=VALUE` per line. Outside a here-document, a
line that is blank ([store model, Store
terminology](../memo.md#store-terminology)) or starts with `#` is dropped when
parsing. Every other line has an `=`. The first `=` ends the key. A key written
with `\` as its first byte has that byte removed: `\#x` is the key `#x`, `\\x`
is `\x`. Every later rule on keys applies to the key after that removal. A key
is one or more bytes other than carriage return (0x0D).

1. In `description` in `store/properties`, `rationale` and `provenance` in
   `annotations` and every key that starts with `@`, a value that is exactly
   `<<WORD` opens a **here-document**. The value of a here-document is the lines
   that follow, up to the first line that is exactly `WORD`. WORD is one or more
   bytes other than space (0x20), tab (0x09) and line feed (0x0A). The line feed
   before that line is not part of the value. In a here-document, a line made of
   one or more `\` and then a marker line loses one `\`. Nothing else in it is
   expanded or escaped.
2. A here-document whose entry ends before its WORD line is a broken property.
3. A key that starts with `@` is an extension property ([store model, Extension
   properties](../memo.md#extension-properties)). Any other key is a problem
   unless the section defines it.
4. A section defines, for each of its keys, whether the key repeats. When a key
   that doesn't repeat appears on several lines, the implementation uses the
   last line ([Problems](#problems), `duplicate-property`). Earlier lines are
   not checked.

### Free-form

Leading and trailing blank lines ([store model, Store
terminology](../memo.md#store-terminology)) are trimmed. A line made of one or
more `\` and then a marker line loses one `\`. Every other line is kept as
written. The line feed ending the last line is not part of the text.

## Store sections

### `store/properties`

[Key-value](#key-value): the version, name and description of the store ([store
model, Store properties](../memo.md#store-properties)). The section and its keys
`version` and `name` are required. Every byte of a value is literal ([query
language, Filters](../memo.md#filters)).

| Key | Repeats | Value |
|---|---|---|
| `version` | no | The version the store is written for ([Versions](../memo.md#versions)). |
| `name` | no | The name of the store ([store model, Name](../memo.md#name)). |
| `description` | no | The description of the store. |

```
-- store/properties --
version=1.0
name=github.com/example/handbook/best-practices.memo
description=Engineering practices shared across the team's repos.
```

### `store/imports`

[Key-value](#key-value), one line per import ([store model,
Imports](../memo.md#imports)). Every byte of a value is literal ([query
language, Filters](../memo.md#filters)).

| Key | Repeats | Value |
|---|---|---|
| `import` | yes | A store name ([store model, Name](../memo.md#name)), imported under its deduced alias. |
| any other key not starting with `@` | no | A store name, imported under the key as its alias. |

An extension that defines an `@` key specifies whether it is an import.

```
-- store/imports --
vendor=github.com/example/vendor-docs/product-details.memo
team=github.com/example/handbook/team-details.memo
import=github.com/example/handbook/best-practices.memo
```

1. A store name splits at each `/` into elements. The **deduced alias** is the
   last element of the store name, up to the first dot in the element, or the
   whole element if it has no dot: `best-practices` for
   `github.com/example/handbook/best-practices.memo`, `foo` for
   `foo.bar.memo`.
2. An `import` line whose deduced alias would be empty or would start with `@`
   (0x40) is broken. A broken import has no alias.
3. The rule on shared aliases (4) and the `import` problem ([store model,
   Imports](../memo.md#imports)) don't apply to an import whose alias starts
   with `@`.
4. An alias names one import. When several imports have the same alias, explicit
   or deduced, the implementation uses the last of them ([Problems](#problems),
   `duplicate-property`). Earlier imports with that alias are not checked.

### `store/types`

[Key-value](#key-value), one line per type ([store model,
Typing](../memo.md#typing)).

| Key | Repeats | Value |
|---|---|---|
| an attribute name | no | A type, written as in [query language, Types](../memo.md#types). |

```
-- store/types --
topic=string
priority=number
```

### `store/docs`

The documentation of the store ([store model,
Documentation](../memo.md#documentation)).

```
-- store/docs --
topic                # A system, tool or kind of artifact the work is about
activity             # The kind of work done within a topic
activity=writing     # Prose about concepts and ideas that stands on its own
topic=release\ notes # Notes shipped with a release
repo=example/*       # The team's open-source repos
```

1. A line that is blank ([store model, Store
   terminology](../memo.md#store-terminology)) or starts with `#` is dropped
   when parsing. A line written with `\` as its first byte has that byte
   removed: `\#x # ...` documents the attribute name `#x`.
2. Every other line starts with an attribute name, or with an attribute whose
   value is in filter notation ([query language, Filters](../memo.md#filters)).
   The attribute name or attribute ends at the first space or tab that isn't
   escaped, so a space in a value is `\ `.
3. One or more spaces or tabs, `#`, and one or more spaces or tabs may follow.
   The documentation starts at the first byte after the `#` that is neither a
   space nor a tab, and every byte of it is literal. A line without them, or one
   that ends after the `#`, has empty documentation.
4. A store documents an attribute name, and a value ([store model,
   Documentation 2](../memo.md#documentation)), on one line. When it does so on
   several lines, the implementation uses the last of them
   ([Problems](#problems), `duplicate-property`). Earlier lines are not checked.
5. A line whose attribute name starts with `@` (0x40) is reserved for
   extensions. An implementation ignores it, unless an extension it supports
   defines it.

### `store/values/static`

[Key-value](#key-value), one line per static value ([store model, Value
sources](../memo.md#value-sources)).

| Key | Repeats | Value |
|---|---|---|
| an attribute name | yes | The value of the attribute. |

Each line is a static value in raw form ([query language,
Notifications](../memo.md#notifications)), its key written as
[Key-value](#key-value) specifies.

```
-- store/values/static --
arch=arm64
os=linux
os=unix
```

### `store/values/dynamic`

[Key-value](#key-value): the injectors of the store ([store model,
Injectors](../memo.md#injectors)).

| Key | Repeats | Value |
|---|---|---|
| `linux` | no | The `linux` injector. |
| `darwin` | no | The `darwin` injector. |
| `windows` | no | The `windows` injector. |
| `unix` | no | The `unix` injector. |
| `default` | no | The `default` injector. |

A value is a command line: the arguments of the injector ([store model,
Injectors 1](../memo.md#injectors)), the first of which is the name of its
program.

1. The arguments are separated by unescaped spaces (0x20) and tabs (0x09).
   Spaces and tabs around an argument are not part of it.
2. A `\` before a space, a tab or another `\` makes that byte literal and is
   removed. Every other `\` is literal, and so is every other byte:
   `C:\ProgramData\x` is one argument with its backslashes.
3. A value with no argument is broken.

```
-- store/values/dynamic --
linux=detect-model
windows=json-injector C:\ProgramData\memo\machine\ name.json machine=.name
```

### `store/bin/NAME`

[Free-form](#free-form): the program of the store named NAME ([store model,
Injectors 1](../memo.md#injectors)). NAME is one element ([Entry
names 1](#entry-names)). The program is the text of the entry, followed by a
line feed.

```
-- store/bin/detect-model --
#!/bin/sh
tr '\0' '\n' </proc/"$CLAUDE_PID"/cmdline | sed -n 's/^--model=/model=/p'
```

## Memo sections

### `pragmas`

[Key-value](#key-value), one line per pragma ([store model,
Pragmas](../memo.md#pragmas)), keyed `filter`, `before`, `after` and `state`.
The filters of a memo are in the order of their `filter` lines.

The value after `filter=` is the filter exactly as written in the query
language.

```
-- go-errors/pragmas --
filter=activity=coding language=go
filter=activity=reviewing language=go
after=go-style
before=best-practices/errors
```

### `annotations`

[Key-value](#key-value), one line per annotation ([store model,
Annotations](../memo.md#annotations)), keyed `rationale` and `provenance`. Every
byte of a value is literal ([query language, Filters](../memo.md#filters)).

```
-- go-errors/annotations --
@owner=platform
@since=1.4
rationale=<<EOF
The call site's context ends up in the message, so a failure deep in a
call chain still says where it started.
EOF
provenance=A review that found an error with no hint of where it was raised.
```

### `instructions`

[Free-form](#free-form): the instructions of the memo ([store model,
Instructions](../memo.md#instructions)).

Instructions that differ from the block an implementation prints for them
([output, Layout 2](../memo.md#layout)) can't be stored in this encoding.

## Memo references

An unqualified memo reference ([store model, Memo
references](../memo.md#memo-references)) is written as its slug. A qualified
memo reference is written `ALIAS/SLUG`, where the last `/` ends the alias
(`company/team/errors`: alias `company/team`, slug `errors`). `ALIAS/SLUG`
refers to the memo SLUG in the store imported as ALIAS
([`store/imports`](#storeimports)).

## Memo order

A store orders its memos by the position of their `instructions` entries. Memos
without an `instructions` entry follow, by the position of their first entry.

## Problems

The rules of [store model, Store problems](../memo.md#store-problems) apply,
with these additions.

| Problem | Rule | Omitted |
|---|---|---|
| `utf-8` | The file isn't UTF-8 ([Layout](#layout)). | The store. |
| `version` | The `store/properties` section is missing. | The store. |
| `entry` | An entry name names neither a section nor a program ([`store/bin/NAME`](#storebinname)), or breaks [Layout](#layout) other than by appearing more than once. | The entry. |
| `duplicate-entry` | An entry name appears more than once. | Nothing. |
| `duplicate-property` | A key that doesn't repeat appears on more than one line ([Key-value 4](#key-value)), two `store/imports` lines share an alias ([`store/imports` 4](#storeimports)), or two `store/docs` lines document the same attribute name or the same value ([`store/docs` 4](#storedocs)). | Nothing. |

A line that breaks [Syntaxes](#syntaxes) or [`store/docs`](#storedocs) is a
broken property. The problem is `store` in `store/properties`, `pragmas` in
`pragmas`, and `property` in `store/imports`, `store/types`, `store/docs`,
`store/values/static`, `store/values/dynamic` or `annotations`. A key that
doesn't repeat but appears on more than one line isn't a broken property: it is
the problem `duplicate-property` ([Key-value 4](#key-value)).

The detail of a problem also names the entry the problem is in, if there is one.
When no store has the name imported on line 7 of [Example](#example), the report
line of the problem can read:

```
BROKEN: import: github.com/example/notes/go.memo store/imports:7 imports github.com/example/team/conventions.memo
```

## Linting

Besides the cases in [store model, Linting](../memo.md#linting), linters may
check for the following cases, which are valid but likely unintended:

| Case | Rule |
|---|---|
| `blank-line` | A blank line in a key-value section. |
| `scattered-memo` | A memo whose entries are not adjacent. |
| `bom` | A file that starts with a byte order mark (0xEF 0xBB 0xBF). |

A **lint directive** ([store model, Linting](../memo.md#linting)) is a line
that starts with `#`, in the comment of the file or among the comment lines of
a key-value section or `store/docs` ([Syntaxes](#syntaxes), [`store/docs`
1](#storedocs)). After the `#` and optional spaces or tabs come a word from the
table, spaces or tabs, and the names of cases separated by `,`. Spaces and tabs
around a name are not part of it. A name followed by `?` is allowed to ignore
none: `# lint-ignore-memo undocumented?`.

| Lint directive | Where | Ignores the cases |
|---|---|---|
| `lint-ignore` | a key-value section or `store/docs` | on the next line of the entry that doesn't start with `#` |
| `lint-ignore-memo` | a memo's `pragmas` or `annotations` | of the memo, on a line of one of its entries or on none |
| `lint-ignore-file` | the comment of the file ([Layout 3](#layout)) | of the file |

A lint directive outside the place its row names is the case `unused-ignore`.

## Example

```
Notes for whoever maintains this store.
-- store/properties --
version=1.0
name=github.com/example/notes/go.memo
description=Go conventions, and the model the work is done with.
-- store/imports --
team=github.com/example/team/conventions.memo
-- store/types --
language=string
model=string
priority=number
-- store/docs --
language    # The language of the work
model       # The model answering, as its API id
priority    # How urgent the work is, 1 to 5, passed by the caller
language=go # Go, the language at go.dev
-- store/values/dynamic --
linux=detect-model
-- store/bin/detect-model --
#!/bin/sh
tr '\0' '\n' </proc/"$CLAUDE_PID"/cmdline | sed -n 's/^--model=/model=/p'
-- go-errors/pragmas --
# Reviews get it too.
filter=activity=coding language=go priority>=3
filter=activity=reviewing language=go
after=team/go-style
-- go-errors/annotations --
rationale=The call site's context ends up in the message.
-- go-errors/instructions --
Wrap errors with fmt.Errorf("...: %w", err).
```
