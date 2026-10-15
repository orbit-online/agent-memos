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
- **Section**: one part of a memo (its pragmas, its instructions) or of
  the store's metadata (its name and description, its imports).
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

1. Text before the first marker line is the store's comment (txtar's
   archive comment). It is free-form: any text is valid there, and memo
   ignores it.
2. An entry named `<slug>/<section>` is a section of the memo `<slug>`.
3. An entry whose name has no slash is a section of the store.
4. A slug is a single path element, so it never contains `/`. **Open**:
   which characters a slug may contain beyond what `fs.ValidPath`
   allows, given that slugs also appear in *references* and in `slug=`
   selectors.
5. Since entry names are unique, a slug can't be used twice in one store.

Entries may come in any order. A memo's entries need not be adjacent,
and the store's sections may come before, between or after memos.
Suggested order within a memo: `pragmas`, `annotations`,
`instructions`.

**Open**: unknown entries, in a memo and at the store's root, including
the test sections stores have today (tests are not part of this spec).

## Syntaxes

Every section uses one of two syntaxes: *properties* or *free-form*.

### Properties

One `KEY=VALUE` per line. The first `=` ends the key.

1. A value that is exactly `<<WORD` opens a here-document: the value is
   the lines that follow, up to the first line that is exactly `WORD`.
   The line break before that line is not part of the value. Nothing in
   a here-document is expanded or escaped, and `WORD` is the author's
   choice, so any text fits. There is no way to write the literal value
   `<<WORD`.
2. A txtar marker line inside a here-document still ends the entry.
3. Outside here-documents, a line starting with `#` is a comment and is
   dropped when parsing. A line starting with `\#` stands for the same
   line with the `\` removed. Inside a here-document, both are content.
4. Blank lines outside here-documents are dropped when parsing.
5. A section defines its keys, either as a fixed set or by a grammar.
   A key without a dot that the section doesn't define is an error. A
   key with a dot is namespaced: it belongs to whoever owns the part
   before the dot, and memo ignores it.
6. Each key a section defines says whether it repeats. A key that
   doesn't repeat given twice is an error. Whether a namespaced key
   repeats is up to its owner.

**Open**: the key grammar, and what a namespace looks like.

### Free-form

Text whose form this spec leaves to the implementation and to whatever
reads it: prose, Markdown, YAML or anything else. Leading and trailing
blank lines are trimmed; everything between them is kept as written. It
has no comments and no escapes.

## Store sections

### `store`

Properties of the store itself. The section is optional, and so is each
key in it.

| Key | Repeats | Value |
|---|---|---|
| `name` | no | The store's name. |
| `description` | no | What the store holds, as prose. memo never prints it. |

The name identifies the store wherever it is loaded; nothing resolves
it to a location. A store without a name can't be imported. Two loaded
stores with the same name are an error.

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
-- store --
name=github.com/example/handbook/best-practices.memo
description=Engineering practices shared across the team's repos.
```

### `imports`

Properties, one per imported store. The value is the store's name.

| Key | Repeats | Value |
|---|---|---|
| `import` | yes | A store name, imported under its deduced alias. |
| any other key | no | A store name, imported under the key as its alias. |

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
   store's `name` satisfies is not an error in this spec; finding it is
   left to a linter, and a processor may treat it as an error.

An alias never contains `/`, since it appears in *references*, and
never contains `.`: an explicit alias is a key, and a dotted key is
namespaced.

## Memo sections

### `pragmas`

Properties a processor acts on. Every such property of a memo goes in
this section. The section is optional.

| Key | Repeats | Value |
|---|---|---|
| `filter` | yes | A query-language *filter*. |
| `before` | yes | A *reference* to a memo whose instructions this memo's come before. |
| `after` | yes | A *reference* to a memo whose instructions this memo's come after. |

1. A memo's *filters* are ORed (query language, Matching 1). No `filter`
   means zero *filters*, an empty disjunction: the memo never matches.
2. The value after `filter=` is the *filter* exactly as the query
   language writes it; the first `=` on the line ends the key, so the
   *filter*'s own `=` signs are part of the value.
3. How memo orders instructions is not part of this spec.

```
-- go-errors/pragmas --
filter=activity=coding language=go
filter=activity=reviewing language=go
after=go-style
before=best-practices/errors
```

**Open**: further keys (proposed so far: `state`).

### `annotations`

Properties about the instructions, for the people and tools maintaining
the memo. memo never prints them. The section is optional.

| Key | Repeats | Value |
|---|---|---|
| `rationale` | yes | Why the instructions exist, as prose. |
| `kind` | yes | `fact`, `directive` or `procedure`. |
| `origin` | no | `correction` (written after a failure), `request` (a stated preference) or `convention` (bookkeeping). |

**Open**: the `kind` and `origin` values (to be workshopped).

```
-- go-errors/annotations --
kind=directive
origin=request
rationale=<<EOF
The call site's context ends up in the message, so a failure deep in a
call chain still says where it started.
EOF
```

### `instructions`

Free-form: the text memo prints for the memo. Optional: absent means
empty.

## References

1. A bare slug refers to the memo with that slug in the referring memo's
   own store.
2. `ALIAS/SLUG` refers to the memo SLUG in the store imported as ALIAS.

Slugs can't contain `/`, so the two forms never overlap.

A reference that resolves to no memo is not an error in this spec; a
store may refer to memos in stores the caller didn't load. Finding such
references is left to a linter, and a processor may treat them as
errors.

## Linting

Valid but likely mistakes, which this spec leaves to linters:

1. A memo with no `filter`, which never matches.
2. A memo with no `instructions`, or empty ones.
3. A blank line in a properties section.
4. An import that no loaded store satisfies.
5. A *reference* that resolves to no memo.
6. A memo whose entries are not adjacent.

## Example

```
Notes for whoever maintains this store.
-- store --
name=github.com/example/notes/go.memo
description=Go conventions.
-- imports --
team=github.com/example/team/conventions.memo
-- go-errors/pragmas --
# Reviews get it too.
filter=activity=coding language=go
filter=activity=reviewing language=go
after=team/go-style
-- go-errors/instructions --
Wrap errors with fmt.Errorf("...: %w", err).
-- go-errors/annotations --
kind=directive
rationale=The call site's context ends up in the message.
```
