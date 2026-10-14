# memo file format

Status: draft. This spec is normative: an implementation that disagrees
with it is wrong. Sections marked **Open** have no agreed text yet.

This spec says how memos are stored. What a memo's *filters* mean is the
query language's ([query-language.md](query-language.md)); how memo loads
stores, evaluates calls and prints results is not part of this spec.

## Model

- **Store**: one file holding zero or more memos and the store's own
  metadata.
- **Memo**: one entry in a store, identified by its *slug*.
- **Slug**: the name of a memo, unique within its store.
- **Section**: one part of a memo (its *filters*, its instructions) or of
  the store's metadata (its name, its imports).
- **Reference**: how one memo names another, in its own store or in an
  imported one.

A file name has no meaning, its extension included. A caller that loads
several files loads several stores.

## Principle

The format rejects only what is ambiguous or harmful. What is merely
pointless, such as a memo with no *filters*, is valid and left to a
linter.

## Layout

A store is a [txtar](https://pkg.go.dev/golang.org/x/tools@v0.52.0/txtar)
archive: file entries, each starting with a marker line
`-- NAME --` and running to the next marker line. Entry names are
slash-separated paths, read as
[`txtar.FS`](https://pkg.go.dev/golang.org/x/tools@v0.52.0/txtar#FS)
reads them: every name must satisfy
[`fs.ValidPath`](https://pkg.go.dev/io/fs#ValidPath), and a name may not
appear twice or be both an entry and the directory of another.

1. Text before the first marker line is an error.
2. An entry named `<slug>/<section>` is a section of the memo `<slug>`.
3. An entry whose name has no slash is a section of the store.
4. A slug is a single path element, so it never contains `/`. **Open**:
   which characters a slug may contain beyond what `fs.ValidPath`
   allows, given that slugs also appear in *references* and in `slug=`
   selectors.
5. Since entry names are unique, a slug can't be used twice in one store.

**Open**: whether a memo's entries must be contiguous, and whether
section order is free.

**Open**: unknown entries, in a memo and at the store's root, including
the test sections stores have today (tests are not part of this spec).

## Store sections

### `name`

One line: the store's name, in double quotes. The name identifies the
store wherever it is loaded; nothing resolves it to a location.

A name is a module path as Go's
[`module.CheckPath`](https://pkg.go.dev/golang.org/x/mod@v0.42.0/module#CheckPath)
accepts it, without its second constraint (the `/vN` and `gopkg.in/`
rules), and ends in `.memo`. In short: slash-separated elements of ASCII
letters, digits, `-`, `.`, `_` and `~`; a first element of lower-case
letters, digits, dots and dashes, with at least one dot and not starting
with a dash; no element starting with a dot. The first element is by
convention a domain the store's author controls, which keeps names
unique without a registry.

```
-- name --
"github.com/example/handbook/best-practices.memo"
```

**Open**: whether `name` is required, or a store without one simply
can't be imported.

### `imports`

One import per line: an optional alias, then a store name in double
quotes, as in a Go import declaration.

```
-- imports --
vendor "github.com/example/vendor-docs/product-details.memo"
team "github.com/example/handbook/team-details.memo"
"github.com/example/handbook/best-practices.memo"
```

1. Without an alias, the alias is the name's last element without
   `.memo`: `best-practices` above.
2. Go's `.` and `_` import forms don't exist.
3. An import names a store; it never loads one. An import that no loaded
   store's `name` satisfies is an error when the store is loaded.

**Open**: two imports with the same alias; two loaded stores with the
same name.

**Open**: a `description` section.

## Memo sections

### `filters`

One query-language *filter* per line. A memo's *filters* are ORed
(query language, Matching 1).

1. The section is optional. An absent or empty section means zero
   *filters*, an empty disjunction: the memo never matches.
2. Blank lines are dropped when parsing. A blank line is never an empty
   *filter*, which would match every call.

```
-- go-errors/filters --
activity=coding language=go
activity=reviewing language=go
```

### `instructions`

The text memo prints for the memo. Optional: absent means empty. Leading
and trailing blank lines are trimmed; everything between them is kept as
written.

### Properties

`pragmas` and `annotations` hold properties, one `KEY=VALUE` per line.
The first `=` ends the key.

1. A value that is exactly `<<WORD` opens a here-document: the value is
   the lines that follow, up to the first line that is exactly `WORD`.
   The line break before that line is not part of the value. Nothing in
   a here-document is expanded or escaped, and `WORD` is the author's
   choice, so any text fits. There is no way to write the literal value
   `<<WORD`.
2. A txtar marker line inside a here-document still ends the entry.
3. A key may repeat.
4. Blank lines outside here-documents are dropped when parsing.
5. A key without a dot must be one this spec defines for the section;
   any other is an error. A key with a dot is namespaced: it belongs to
   whoever owns the part before the dot, and memo ignores it.

**Open**: the key grammar, and what a namespace looks like.

### `pragmas`

Properties memo acts on.

**Open**: the vocabulary (proposed so far: `before` and `after` taking
*references*, `state`).

### `annotations`

Properties about the instructions, for the people and tools maintaining
the memo. memo never prints them.

- `rationale`: why the instructions exist. A memo may give several.
- `kind`: `fact`, `directive` or `procedure`. A memo may give several.
- `origin`: `correction` (written after a failure), `request` (a stated
  preference) or `convention` (bookkeeping).

**Open**: the `kind` and `origin` values, and whether `origin` may repeat
(to be workshopped); where a rationale's sources go.

```
-- go-errors/annotations --
kind=directive
origin=request
rationale=<<EOF
The call site's context ends up in the message, so a failure deep in a
call chain still says where it started.
EOF
```

## References

1. A bare slug refers to the memo with that slug in the referring memo's
   own store.
2. `ALIAS/SLUG` refers to the memo SLUG in the store imported as ALIAS.

Slugs can't contain `/`, so the two forms never overlap.

## Example

```
-- name --
"github.com/example/notes/go.memo"
-- imports --
team "github.com/example/team/conventions.memo"
-- go-errors/filters --
activity=coding language=go
-- go-errors/instructions --
Wrap errors with fmt.Errorf("...: %w", err).
-- go-errors/annotations --
kind=directive
rationale=The call site's context ends up in the message.
```
