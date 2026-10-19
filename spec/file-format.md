# memo file format

Version: format 1.0. Status: draft. This spec is normative: an
implementation that disagrees with it is wrong. Sections marked **Open**
have no agreed text yet.

This spec says how memos are stored. What a memo's *filters* mean is the
query language's ([query-language.md](query-language.md)); how memo loads
stores, evaluates calls and prints results is not part of this spec,
beyond what it leaves out of a broken store (Problems).

The spec exists so that a store works the same in every implementation
that follows it. Each store states the versions it was written for
(Versions), so migrating it to a newer version has a known source and
target and can be left to tools.

## Model

- **Store**: one file holding zero or more memos and the store's own
  metadata.
- **Memo**: the entries of a store that share a *slug*, one per
  section.
- **Slug**: the name of a memo, unique within its store.
- **Section**: one part of a memo (its pragmas, its instructions) or of
  the store's metadata (its name and description, its imports, its
  definitions).
- **Memo reference**: how one memo names another, in its own store or in an
  imported one.

A file name has no meaning, its extension included. A caller that loads
several files loads several stores.

## Principle

Every choice in this format serves readability and editability, for
people and AI models alike: as little syntax as possible around the text
that matters.

The format rejects only what is ambiguous or harmful. What is merely
pointless, such as a memo with no *filters*, is valid and left to a
linter.

## Versions

A version is `MAJOR.MINOR`, two decimal numbers without leading zeros,
numbered as HTTP's are
([RFC 9110, section 2.5](https://www.rfc-editor.org/rfc/rfc9110.html#section-2.5)):
a new major version for incompatible changes, a new minor version for
additions. Corrections to the text that change no meaning get no new
number.

1. Within a major version, a new minor version only widens what is
   valid: a store valid under 1.1 is valid under 1.4, with the same
   meaning. Anything else needs a new major version.
2. A store states the oldest format version it needs in `format`, and
   the oldest query language version its *filters*, and the query
   language's lookups in its instructions, need in `query`, and the
   oldest output version its instructions were written for in `output`
   (`store` section). An implementation that doesn't support that
   major version, or supports only an older minor version, rejects the
   store (Problems, `version`).
3. The file format carries *filters* as single lines, so a query
   language version whose *filters* can span lines needs a format
   version that can carry them. Format 1 carries query language 1.

## Layout

A store is UTF-8. A file that isn't valid UTF-8 is not a store. A
byte order mark (0xEF 0xBB 0xBF) at the very start of a store is
ignored. Lines end in a line feed (0x0A); a carriage return (0x0D)
right before a line feed is ignored, everywhere in a store.

A store is a txtar archive. The rules below are txtar's, restated so
this spec stands on its own; they follow the
[`txtar`](https://pkg.go.dev/golang.org/x/tools@v0.52.0/txtar) package
at v0.52.0.

1. A marker line starts with `-- `, ends with ` --`, and has text
   between the two. That text, with leading and trailing spaces (0x20)
   and tabs (0x09) removed, is the entry's name; if nothing is left,
   the line is not a marker line.
2. An entry starts at its marker line and runs to the next marker line
   or the end of the file. The lines in between are its content.
3. Text before the first marker line is the store's comment. It is
   free-form: any text is valid there, and memo ignores it.
4. A file that doesn't end in a line feed is read as if it did.

Entry names:

1. A name is a sequence of elements separated by `/`. No element is
   empty, `.` or `..`, so a name never starts or ends with `/`.
2. A name may not appear twice in a store, and may not be both an
   entry and the leading elements of another (`a` beside `a/b`), so
   every store can be extracted to a directory tree. Both checks compare
   names byte for byte. Names that differ only in ways a file system
   ignores, such as case or Unicode normalization, are valid; how an
   extractor handles them is up to it.
3. An entry whose name has no slash belongs to the store. An entry
   named `<slug>/<section>` belongs to the memo `<slug>`.
4. An entry with any element that starts with `@` (0x40) is the
   author's, at any depth (`@notes`, `go-errors/@notes`,
   `go-errors/@drafts/v2`), and memo ignores it. A slug that starts
   with `@` therefore names no memo.
5. Every other entry is a section this spec defines: a store section
   at the root, a memo section as `<slug>/<section>`. Any other entry
   is an error. A slug can't equal the name of a store section the
   store has (rule 2).
6. A slug contains no `/` (0x2F), line feed (0x0A) or carriage return
   (0x0D), and neither starts nor ends with a space or tab, which a
   marker line trims from the name. Every other character is the
   author's choice, and two slugs are the same only if their bytes are.
7. Since entry names are unique, a slug can't be used twice in one store.

Entries may come in any order. A memo's entries need not be adjacent,
and the store's sections may come before, between or after memos.
Suggested order: the store's sections first, right after the comment
(`store`, `imports`, `facets`, `terms`), then each memo's entries
together as `pragmas`, `annotations`, `instructions`.

## Syntaxes

Every section uses one of two syntaxes: *properties* or *free-form*.

### Properties

One `KEY=VALUE` per line. The first `=` ends the key. A key is one or
more bytes other than `=` (0x3D), line feed (0x0A) and carriage return
(0x0D), and doesn't start with `#` (0x23). A line outside a
here-document with no `=`, or with nothing before it, is an error.

1. A value that is exactly `<<WORD` opens a here-document: the value is
   the lines that follow, up to the first line that is exactly `WORD`.
   The line break before that line is not part of the value. Nothing in
   a here-document is expanded or escaped, and `WORD` is the author's
   choice, so any text fits. There is no way to write the literal value
   `<<WORD`.
2. A txtar marker line inside a here-document still ends the entry.
3. Outside here-documents, a line starting with `#` is a comment and is
   dropped when parsing. Inside a here-document, it is content.
4. Blank lines outside here-documents are dropped when parsing.
5. A key that starts with `@` is not this spec's: it belongs to
   whoever uses it, and memo ignores it. Any other key must be one the
   section defines, as a fixed set or by a grammar; any other is an
   error.
6. Each key a section defines says whether it repeats. A key that
   doesn't repeat given twice is an error. Whether an `@` key repeats
   is up to whoever uses it.

### Free-form

Text whose form this spec leaves to the implementation and to whatever
reads it: prose, Markdown, YAML or anything else. Leading and trailing
blank lines are trimmed; everything between them is kept as written. It
has no comments and no escapes.

## Store sections

### `store`

Properties of the store itself. The section is required, and so are
`format`, `query` and `output`.

| Key | Repeats | Value |
|---|---|---|
| `format` | no | The oldest format version the store needs (Versions). |
| `query` | no | The oldest query language version its *filters*, and the query language's lookups in its instructions, need (Versions). |
| `output` | no | The oldest output version its instructions were written for ([output.md](output.md), Version). |
| `name` | no | The store's name. |
| `description` | no | What the store holds, as prose. memo never prints it. |

The name identifies the store wherever it is loaded; nothing resolves
it to a location. A store without a name can't be imported. Two loaded
stores with the same name are an error (Problems, `duplicate-store`).

A name, in [ABNF](https://www.rfc-editor.org/rfc/rfc5234). Its terminal
values are bytes, the encoding RFC 5234 section 2.4 leaves to the
specification using it:

```abnf
store-name = first *( "/" element )
first      = 1*( %x61-7A / DIGIT / "-" / "." / %x80-FF )
element    = 1*( ALPHA / DIGIT / "-" / "." / "_" / "~" / %x80-FF )
```

1. The first element contains a dot and doesn't start with `-`.
2. No element starts or ends with `.`.
3. The name ends in `.memo`.
4. Two names are the same only if their bytes are, as with slugs.

The first element is by convention a domain the store's author
controls, which keeps names unique without a registry. The rules follow
Go's module paths, without their version and platform rules, and
allow any byte from 0x80 up.

```
-- store --
format=1.0
query=1.0
output=1.0
name=github.com/example/handbook/best-practices.memo
description=Engineering practices shared across the team's repos.
```

### `imports`

Properties, one per imported store. The value is the store's name.

| Key | Repeats | Value |
|---|---|---|
| `import` | yes | A store name, imported under its deduced alias. |
| any other key not starting with `@` | no | A store name, imported under the key as its alias. |

```
-- imports --
vendor=github.com/example/vendor-docs/product-details.memo
team=github.com/example/handbook/team-details.memo
import=github.com/example/handbook/best-practices.memo
```

1. The deduced alias is the name's last element up to its first dot:
   `best-practices` above, `foo` for `foo.bar.memo`. No element of a
   name starts with a dot, so it is never empty.
2. Two imports with the same alias, deduced or not, are an error. So are
   two imports of the same name.
3. An import names a store; it never loads one. An import that no loaded
   store's `name` satisfies is valid, and a problem (Problems,
   `import`).

An explicit alias is a key, so it doesn't start with `@`. It may
contain `/` (Memo references).

### `facets`

Properties defining *names*, most of them *facets* (query language,
Model). The section is optional.

| Key | Repeats | Value |
|---|---|---|
| a *name* | yes | A definition of the *name*. |

```
-- facets --
topic=A system, tool or kind of artifact the work is about
activity=The kind of work done within a topic
```

### `terms`

Properties defining values of *names*, most of them *terms* of *facets*
(query language, Model). The section is optional.

| Key | Repeats | Value |
|---|---|---|
| a *name* | yes | A value, then one or more spaces or tabs, then a definition of the value. |

```
-- terms --
activity=writing Prose about concepts and ideas that stands on its own
activity=writing Text about how a tool works, once it no longer follows the tool
topic=release\ notes Notes shipped with a release
repo=example/* The team's open-source repos
```

1. The value is written as in an `=` *constraint* of a *filter*,
   escapes, globs and sets included. It ends at the first space or tab
   that isn't escaped, so a space in it is `\ `.
2. A set defines each of its members.
3. A line defines the value it equals: the same bytes once escapes
   are removed, with the same ones special to a glob.
   `repo=example/*` defines the glob, not the repos it matches.

Both sections:

1. A key that isn't a query-language *name* is an error.
2. Each line is one definition; a repeated key gives a *name*, or
   a value, several definitions.
3. A definition is one line: a here-document holding a line feed is
   an error.
4. A *name* that starts with `@` belongs to an extension (query
   language, Extensions) and can't be a key here; the extension
   defines it.
5. A store may define *names* and values its own *filters* don't use,
   and a store with only definitions is valid.

## Memo sections

### `pragmas`

Properties a processor acts on. Every such property of a memo goes in
this section. The section is optional.

| Key | Repeats | Value |
|---|---|---|
| `filter` | yes | A query-language *filter*. |
| `before` | yes | A *memo reference* to a memo whose instructions this memo's come before. |
| `after` | yes | A *memo reference* to a memo whose instructions this memo's come after. |
| `state` | no | `enabled` or `disabled`. Absent means `enabled`. |

1. A memo's *filters* are ORed (query language, Matching 1). No `filter`
   means zero *filters*, an empty disjunction: the memo never matches.
2. The value after `filter=` is the *filter* exactly as the query
   language writes it; the first `=` on the line ends the key, so the
   *filter*'s own `=` signs are part of the value. A *filter* is one
   line, so a here-document holding a line feed is an error.
3. How memo orders instructions beyond Memo order, and what it does
   with a disabled memo, is not part of this spec.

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

Properties about the instructions, for the people and tools maintaining
the memo. memo never prints them. The section is optional.

| Key | Repeats | Value |
|---|---|---|
| `rationale` | yes | Why the instructions exist, as prose. |

Other annotations are `@` keys, which this spec leaves to whoever uses
them; `@owner` and `@since` below are an example.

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

Free-form: the text memo prints for the memo. Optional: absent means
empty.

## Memo references

1. A bare slug refers to the memo with that slug in the referring memo's
   own store.
2. `ALIAS/SLUG` refers to the memo SLUG in the store imported as ALIAS.

Slugs can't contain `/`, so a *memo reference* without one is a bare
slug, and in one with a `/`, the last `/` separates the alias from the
slug (`company/team/errors`: alias `company/team`, slug `errors`). An `@`
key's value may be a *memo reference*; it resolves the same way.

A *memo reference* that resolves to no memo is valid: a store may refer
to memos in stores the caller didn't load. Finding such references is
left to a linter (Linting 4).

## Memo order

A store orders its memos by the position of their `instructions`
entries: the memo whose `instructions` entry comes first is first. A
memo without one has no position. The other entries' positions mean
nothing, and entries may still come in any order (Layout); the order
matters only where a processor uses it.

## Problems

A processor that finds a problem in a store leaves out the part of it
the table names, reports the problem by its name, and uses the rest.
Every rule this spec calls an error is a problem, and so is a missing
import. Leaving a part out only ever removes instructions from what memo
prints: it never adds one or changes what one says.

| Problem | Rule | Left out |
|---|---|---|
| `encoding` | The file isn't UTF-8 (Layout). | The store. |
| `version` | The `store` section is missing; `format`, `query` or `output` is missing, malformed or a version the processor doesn't support (Versions). | The store. |
| `store` | Any other broken line in the `store` section. | The line. A store whose `name` is left out is unnamed. |
| `duplicate-store` | A store has the same `name` as one before it in store order. | The later store. |
| `entry` | An entry name breaks Layout, names no section, or is both an entry and the leading elements of another. | The entry. |
| `duplicate-entry` | An entry name appears twice, or a slug equals the name of a store section the store has. | The memo; for a store section given twice, the store. |
| `pragmas` | A broken line in a memo's `pragmas`. | The memo. A broken `filter` line leaves out only that *filter*, since *filters* are ORed. |
| `property` | A broken line in `imports`, `facets`, `terms` or `annotations`. | The line. Imports sharing an alias or a name are all left out. |
| `import` | An import that no loaded store satisfies (`imports`). | Nothing; *memo references* through it resolve to nothing, and the definitions the store relies on from it are missing. |

A broken line is one that breaks Syntaxes or its section's rules: no
`=`, a key the section doesn't define, a key that doesn't repeat given
twice, or a value its section rejects.

A problem's detail names the store by its `name`, or, for an unnamed
store, however the processor locates it, then the entry. How problems
are shown is the output spec's (output, Reports).

## Linting

Valid but likely mistakes, which this spec leaves to linters:

1. A memo with no `filter`, which never matches.
2. A memo with no `instructions`, or empty ones.
3. A blank line in a properties section.
4. A *memo reference* that resolves to no memo.
5. A memo whose entries are not adjacent.
6. A *name* or value with an empty definition.
7. A definition of a *name* or value no loaded *filter* uses, and a
   *name* or value used by a *filter* that no loaded store defines.

## Example

```
Notes for whoever maintains this store.
-- store --
format=1.0
query=1.0
output=1.0
name=github.com/example/notes/go.memo
description=Go conventions.
-- imports --
team=github.com/example/team/conventions.memo
-- facets --
language=The programming language the work is in
-- terms --
language=go Go, the language at go.dev
-- go-errors/pragmas --
# Reviews get it too.
filter=activity=coding language=go
filter=activity=reviewing language=go
after=team/go-style
-- go-errors/instructions --
Wrap errors with fmt.Errorf("...: %w", err).
-- go-errors/annotations --
rationale=The call site's context ends up in the message.
```
