# memo txtar encoding

Version: format 1.0. Status: draft. This spec is normative: an
implementation that disagrees with it is wrong. A rule is stated in the
indicative. The word "may" grants a permission. Text labelled
Informative states no requirement.

This spec is an encoding of the store model
([store-model.md](../store-model.md)): it specifies how a store is
stored in a txtar file. The store model specifies what a store contains
and the meaning of its contents. The query language
([query-language.md](../query-language.md)) specifies the meaning of a
memo's filters. The Versions spec ([versions.md](../versions.md))
specifies how versions work. Words those specs define have the same
meaning in this spec.

## Model

- **File**: one store. A file name has no meaning, its extension
  included. An implementation that loads several files loads several
  stores.
- **Entry**: a named part of a file ([Layout](#layout)).
- **Section**: an entry that contains one group of the properties of the
  store or of a memo ([Store sections](#store-sections), [Memo
  sections](#memo-sections)). A script is an entry, not a section
  ([`store/bin/NAME`](#storebinname)).

| Store model | File format |
|---|---|
| memo version, output version | `store/properties` section, `memo`, `output` |
| name, description | `store/properties` section, `name`, `description` |
| imports | `store/imports` section |
| types | `store/types` section |
| definitions of attribute names | `store/facets` section |
| definitions of values | `store/terms` section |
| static values | `store/values/static` section |
| injectors | `store/values/dynamic` section |
| scripts | `store/bin/NAME` entries |
| a memo | the entries `SLUG/SECTION` |
| pragmas | `SLUG/pragmas` |
| annotations | `SLUG/annotations` |
| instructions | `SLUG/instructions` |
| extension properties | `@` keys in any key-value section |
| memo order | the order of `instructions` entries ([Memo order](#memo-order)) |

## Design goal

This format is for people and AI models to read and edit stores, and
for git to track them. Every choice in it puts as little syntax as
possible around the text that matters.

## Versions

Format versions are numbered as the Versions spec specifies. A store
states its format version in `format`. The format version is the store's
encoding version ([versions, What a store
states](../versions.md#what-a-store-states)).

1. A file has the same meaning across minor versions when it encodes
   the same store, with the same problems.
2. A format version can write a store when every part of the store has
   a form in that version. `format` is the oldest format version that
   can write the store.

## Layout

A store is UTF-8. A file that isn't valid UTF-8 is an `encoding` problem
([Problems](#problems)). Lines end in a line feed (0x0A). Everywhere in
a store, one carriage return (0x0D) right before a line feed is ignored.
A carriage return before that one is kept.

A store is a txtar archive. The txtar format specifies the rules below,
restated so this spec is self-contained. They conform to the
[`txtar`](https://pkg.go.dev/golang.org/x/tools@v0.52.0/txtar) package
at v0.52.0.

1. A **marker line** starts with `-- `, ends with ` --`, and has text
   between the two. That text, with leading and trailing white space
   (characters with Unicode's White_Space property) removed, is the
   entry's name. If nothing remains, the line is not a marker line.
2. An entry starts at its marker line and runs to the next marker line
   or the end of the file. The lines in between are its content.
3. Text before the first marker line is the store's comment. It is
   free-form: any text is valid there. An implementation ignores it.
4. A file that doesn't end in a line feed is read as if it did.

### Entry names

1. A name is a sequence of elements separated by `/`. No element is
   empty, `.` or `..`, so a name never starts or ends with `/`.
2. A name may not appear twice in a store, and may not be both an entry
   and the leading elements of another (`a` beside `a/b`), so every
   store can be extracted to a directory tree. Both checks compare names
   byte for byte. When an entry name appears more than once, the
   implementation uses the last entry. Earlier entries with that name
   are not checked. Names that differ only in ways a file system
   ignores, such as case or Unicode normalization, are valid. Each
   extractor defines how it handles them.
3. An entry whose first element is `store` belongs to the store. Every
   other entry named `SLUG/SECTION` belongs to the memo SLUG.
4. An entry with any element that starts with `@` (0x40) belongs to the
   author (`@notes`, `go-errors/@notes`, `go-errors/@drafts/v2`). An
   implementation ignores it beyond [Entry names 1 and 2](#entry-names).
   A slug that starts with `@` therefore names no memo.
5. Every other entry is a problem unless this spec defines it: a store
   section or a script under `store/`, a memo section as
   `SLUG/SECTION`. A slug is never `store`, so `store/instructions`
   names no section.
6. Besides the store model's rules for slugs ([store model,
   Slug](../store-model.md#slug)), a slug doesn't end in a space (0x20)
   or tab (0x09). A slug that starts with white space ([Layout
   1](#layout)) has no txtar form, since a marker line trims it from the
   name.

Entries may appear in any order.

## Syntaxes

Every section uses one of two syntaxes: **key-value** or free-form.

### Key-value

One `KEY=VALUE` per line. The first `=` ends the key. A key contains no
`=` (0x3D), line feed (0x0A) or carriage return (0x0D). A key written
with `\` as its first byte has that byte removed: `\#x` is the key `#x`,
`\\x` is `\x`. Every later rule on keys applies to the key after that
removal. Outside a here-document, a line with no `=`, or with an empty
key, is a problem.

1. A value that is exactly `<<WORD` opens a **here-document**: the value
   is the lines that follow, up to the first line that is exactly
   `WORD`. WORD is one or more bytes other than space (0x20), tab (0x09)
   and line feed (0x0A). The line break before that line is not part of
   the value. In a here-document, a line made of one or more `\` and
   then a marker line loses one `\`. Nothing else in it is expanded or
   escaped. WORD is the author's choice, so any text fits. The literal
   value `<<WORD` can only be written as a here-document.
2. A txtar marker line inside a here-document still ends the entry. A
   here-document whose entry ends before its WORD line is
   unterminated. An unterminated here-document is a broken property.
   The marker line bounds it, so the next entry is unaffected.
3. Outside here-documents, a line starting with `#` is a comment and is
   dropped when parsing. Inside a here-document, it is content.
4. Blank lines ([store model, Model](../store-model.md#model)) outside
   here-documents are dropped when parsing.
5. A key that starts with `@` is an extension property ([store model,
   Extension properties](../store-model.md#extension-properties)). Any
   other key is a problem unless the section defines it, as a fixed set
   or by a grammar.
6. A section defines, for each of its keys, whether the key repeats.
   When a key that doesn't repeat appears on several lines, the
   implementation uses the last line ([store model,
   Problems](../store-model.md#problems), `duplicate-property`). Earlier
   lines are not checked.

### Free-form

Text in whatever form the implementation and its readers use: prose,
Markdown, YAML or anything else. Leading and trailing blank lines
([store model, Model](../store-model.md#model)) are trimmed. A line made of
one or more `\` and then a marker line loses one `\`. For example, `\--
x --` reads as `-- x --`, and `\\-- x --` as `\-- x --`. Every other
line is kept as written. The line feed ending the last line is not part
of the text. Free-form text has no comments and no other escapes.

## Store sections

### `store/properties`

[Key-value](#key-value): the properties of the store itself ([store
model, Store properties](../store-model.md#store-properties)). The
section and its keys `format`, `memo` and `output` are required. Every
byte of a value is literal ([query language,
Filters](../query-language.md#filters)).

| Key | Repeats | Value |
|---|---|---|
| `format` | no | The oldest format version the store needs ([Versions](#versions)). |
| `memo` | no | The store's memo version. |
| `output` | no | The store's output version. |
| `name` | no | The store's name ([store model, Name](../store-model.md#name)). |
| `description` | no | The store's description. |

```
-- store/properties --
format=1.0
memo=1.0
output=1.0
name=github.com/example/handbook/best-practices.memo
description=Engineering practices shared across the team's repos.
```

### `store/imports`

[Key-value](#key-value), one line per import ([store model,
Imports](../store-model.md#imports)). The value of an import is the
name of the store it imports ([store model,
Name](../store-model.md#name)). Every byte of a value is literal
([query language, Filters](../query-language.md#filters)).

| Key | Repeats | Value |
|---|---|---|
| `import` | yes | A store name, imported under its deduced alias. |
| any other key not starting with `@` | no | A store name, imported under the key as its alias. |

An `@` key here is an extension property ([Key-value 5](#key-value)).
Its extension specifies whether it is an import.

```
-- store/imports --
vendor=github.com/example/vendor-docs/product-details.memo
team=github.com/example/handbook/team-details.memo
import=github.com/example/handbook/best-practices.memo
```

1. An alias is written explicitly as the key of its line, or deduced on
   an `import` line. A store name splits at each `/` into elements. The
   **deduced alias** is the last element of the store name, up to the
   element's first dot, or the whole element if it has no dot:
   `best-practices` for
   `github.com/example/handbook/best-practices.memo`,
   `foo` for `foo.bar.memo`.
2. An alias, explicit or deduced, is one or more bytes other than line
   feed (0x0A) and carriage return (0x0D). An `import` line whose
   deduced alias would be empty is broken. An `import` line whose
   deduced alias would start with `@` (0x40) is broken too. A broken
   import has no alias.
3. An import whose explicit alias starts with `@` belongs to an
   extension, as an extension property does ([store model, Extension
   properties](../store-model.md#extension-properties)). An
   implementation without that extension ignores the import. Rule 4 and
   the `import` problem ([store model,
   Imports](../store-model.md#imports)) don't apply to an import whose
   alias starts with `@`.
4. An alias names one import. When several imports have the same alias,
   explicit or deduced, the implementation uses the last of them ([store
   model, Problems](../store-model.md#problems), `duplicate-property`).
   Earlier imports with that alias are not checked.

An explicit alias is a key, so it contains no `=`. It also can't be
`import`, which as a key declares a deduced alias.

### `store/types`

[Key-value](#key-value), one line per type ([store model,
Types](../store-model.md#types)). The section is optional. An `@` key
here is an extension property ([Key-value 5](#key-value)).

| Key | Repeats | Value |
|---|---|---|
| an attribute name | no | A type, written as in [query language, Types](../query-language.md#types). |

```
-- store/types --
topic=string
priority=number
```

### `store/facets` and `store/terms`

Both sections: each line is one definition. A here-document that
contains a line feed is a problem. An `@` key here is an extension
property ([Key-value 5](#key-value)). Its extension specifies whether
it is a definition.

`store/facets`: key-value lines defining attribute names ([store model,
Definitions](../store-model.md#definitions)). The section is optional.
Every byte of a value is literal ([query language,
Filters](../query-language.md#filters)).

| Key | Repeats | Value |
|---|---|---|
| an attribute name | no | A definition of the attribute name. |

```
-- store/facets --
topic=A system, tool or kind of artifact the work is about
activity=The kind of work done within a topic
```

`store/terms`: key-value lines defining values of attribute names
([store model, Definitions](../store-model.md#definitions)). The
section is optional.

| Key | Repeats | Value |
|---|---|---|
| an attribute name | yes | A value, optionally followed by one or more spaces or tabs and a definition of the value. |

```
-- store/terms --
activity=writing Prose about concepts and ideas that stands on its own
topic=release\ notes Notes shipped with a release
repo=example/* The team's open-source repos
```

A term's value is in filter notation ([query language,
Filters](../query-language.md#filters)), since it defines a value as
filters write it ([store model, Definitions
6](../store-model.md#definitions)). The value ends at the first space
or tab that isn't escaped, so a space in it is `\ `. A value with no
definition after it has an empty definition, which is valid ([store
model, Linting 4](../store-model.md#linting)). Every byte of a
definition is literal. Two lines with the same key whose
values read the same ([query language,
Filters](../query-language.md#filters)) define one value: the
implementation uses the last line ([store model,
Problems](../store-model.md#problems), `duplicate-property`).

### `store/values/static`

[Key-value](#key-value), one line per static value ([store model,
Value sources](../store-model.md#value-sources)). The section is
optional. An `@` key here is an extension property ([Key-value
5](#key-value)).

| Key | Repeats | Value |
|---|---|---|
| an attribute name | yes | The attribute's value. |

Each line is a static value in raw form ([query language,
Notifications](../query-language.md#notifications)), as an injector
writes it ([store model, Injectors 3](../store-model.md#injectors)). A
here-document that contains a line feed is a problem.

```
-- store/values/static --
arch=arm64
os=linux
os=unix
```

### `store/values/dynamic`

[Key-value](#key-value): the store's injectors ([store model,
Injectors](../store-model.md#injectors)). The section is optional.

| Key | Repeats | Value |
|---|---|---|
| `linux` | no | The injector for Linux. |
| `darwin` | no | The injector for macOS. |
| `windows` | no | The injector for Windows. |
| `unix` | no | The injector for every operating system but Windows. |
| `default` | no | The injector for any operating system. |

A value is a command line: the injector's program and its arguments,
as words.

1. The words are the longest runs of bytes without an unescaped space
   (0x20) or tab (0x09).
2. A `\` before a space, a tab or another `\` makes that byte literal
   and is removed. Every other `\` is literal, and so is every other
   byte: `C:\ProgramData\x` is one word with its backslashes.
3. A value with no word is broken.
4. The first word names the program: the script
   `store/bin/WORD` when the store has one ([`store/bin/NAME`](#storebinname)),
   otherwise what the operating system finds for WORD as a command.
   The other words are its arguments.

```
-- store/values/dynamic --
linux=detect-model
windows=json-injector C:\ProgramData\memo\machine\ name.json machine=.name
```

### `store/bin/NAME`

[Free-form](#free-form): a script an injector can run ([store model,
Injectors 1](../store-model.md#injectors)). NAME is one element
([Entry names 1](#entry-names)). The script is the entry's text
followed by a line feed.

1. Except on Windows, a script names its interpreter in a first line
   that starts with `#!`, which the operating system reads.
2. On Windows, the extension of NAME selects the interpreter: `.ps1`
   runs under PowerShell, `.cmd` and `.bat` under `cmd.exe`. A `.cmd`
   or `.bat` script has a carriage return (0x0D) before each line
   feed, since `cmd.exe` can miss a `goto` or `call` label in a script
   without them.
3. A script without its interpreter selected so can't start, and its
   injector fails ([store model, Injectors 6](../store-model.md#injectors)).

```
-- store/bin/detect-model --
#!/bin/sh
tr '\0' '\n' </proc/"$CLAUDE_PID"/cmdline | sed -n 's/^--model=/model=/p'
```

## Memo sections

### `pragmas`

[Key-value](#key-value), one line per pragma ([store model,
Pragmas](../store-model.md#pragmas)), keyed `filter`, `before`, `after`
and `state`. The section is optional. A memo's filters are in the order
of their `filter` lines.

The value after `filter=` is the filter exactly as written in the query
language. A here-document that contains a line feed is a problem.

```
-- go-errors/pragmas --
filter=activity=coding language=go
filter=activity=reviewing language=go
after=go-style
before=best-practices/errors
```

```
-- go-errors/pragmas --
state=disabled
filter=activity=coding language=go
```

### `annotations`

[Key-value](#key-value), one line per annotation ([store model,
Annotations](../store-model.md#annotations)), keyed `rationale`. The
section is optional. Every byte of a value is literal ([query language,
Filters](../query-language.md#filters)).

```
-- go-errors/annotations --
@owner=platform
@since=1.4
rationale=<<EOF
The call site's context ends up in the message, so a failure deep in a
call chain still says where it started.
EOF
```

### `instructions`

[Free-form](#free-form): the memo's instructions ([store model,
Instructions](../store-model.md#instructions)). Optional: a memo without
this section has empty instructions.

A memo's instructions have a txtar form only when they are the block an
implementation prints for them ([output, Layout
2](../output.md#layout)).

## Memo references

An unqualified memo reference ([store model, Memo
references](../store-model.md#memo-references)) is written as its slug.
A qualified memo reference is written `ALIAS/SLUG`. It refers to the
memo SLUG in the store imported as ALIAS ([`store/imports`](#storeimports)).

Slugs can't contain `/`, so a memo reference without one is
unqualified. In a memo reference with a `/`, the last `/` separates the
alias from the slug (`company/team/errors`: alias `company/team`, slug
`errors`).

## Memo order

A store orders its memos by the position of their `instructions`
entries: the memo whose `instructions` entry appears first is ordered
first. The other entries are ignored for order. Entries may still appear
in any order ([Layout](#layout)).

## Problems

The [store model's Problems](../store-model.md#problems) apply, with
these additions.

| Problem | Rule | Omitted |
|---|---|---|
| `encoding` | The file isn't UTF-8 ([Layout](#layout)). | The store. |
| `version` | The `store/properties` section is missing. | The store. |
| `entry` | An entry name names no section, or breaks [Layout](#layout) other than by appearing more than once. | The entry. For `a` beside `a/b`: those of the two that are `@` entries, if any; otherwise the memo `a` when `a` is a store section; otherwise both. |
| `duplicate-entry` | An entry name appears more than once. | Nothing. |

Each `a` beside `a/b` pair is one problem.

A line that breaks [Syntaxes](#syntaxes) or the rules of its section is
a broken property of whatever the section contains. A key that doesn't
repeat, written on more than one line, makes no broken property
([Key-value 6](#key-value)). The problem is `store` in
`store/properties`, `pragmas` in `pragmas`, and `property` in
`store/imports`, `store/types`, `store/facets`, `store/terms`,
`store/values/static`, `store/values/dynamic` or `annotations`. A broken `format`, `memo` or `output` line is a
`version` problem instead. For a broken `filter` line, only that filter
is omitted. An unterminated here-document in `pragmas` ([Key-value
2](#key-value)) is the exception: it breaks the section, so the memo is
omitted.

In addition to what the store model requires ([store model,
Problems](../store-model.md#problems)), a problem's detail names the
entry the problem is in, if there is one.

## Linting

Valid but likely mistakes, besides those of the store model ([store
model, Linting](../store-model.md#linting)), which linters may check:

1. A blank line in a key-value section.
2. A memo whose entries are not adjacent.
3. A file that starts with a byte order mark (0xEF 0xBB 0xBF).

## Example

```
Notes for whoever maintains this store.
-- store/properties --
format=1.0
memo=1.0
output=1.0
name=github.com/example/notes/go.memo
description=Go conventions, and the model the work is done with.
-- store/imports --
team=github.com/example/team/conventions.memo
-- store/types --
language=string
model=string
priority=number
-- store/facets --
language=The programming language the work is in
model=The model answering, as its API id
priority=How urgent the work is, 1 to 5, passed by the caller
-- store/terms --
language=go Go, the language at go.dev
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
