# memo store model

Version: model 1.0. Status: draft. This spec is normative: an
implementation that disagrees with it is wrong. Sections marked **Open**
have no agreed text yet.

This spec says what a store holds and what it means, whatever it is
stored in. What a memo's *filters* mean is the query language's
([query-language.md](query-language.md)); what memo prints is the
output spec's ([output.md](output.md)). How a store is written down is
an encoding's: [file-format.md](file-format.md) defines one, in txtar.
An implementation may store memos in another encoding, a database for
instance, and still follow this spec and the other two. How memo loads
stores and evaluates calls is not part of this spec, beyond what it
leaves out of a broken store (Problems).

The spec exists so that a store means the same in every implementation
that follows it. Each store states the versions it was written for
(Versions), so migrating it to a newer version has a known source and
target and can be left to tools.

## Model

- **Store**: zero or more memos and the store's own properties: its
  versions, name, description, imports and definitions.
- **Memo**: one set of instructions with its *slug*, pragmas and
  annotations.
- **Slug**: the name of a memo, unique within its store.
- **Pragma**: a property of a memo that a processor acts on: its
  *filters*, its place relative to other memos, whether it is enabled.
- **Annotation**: a property of a memo for the people and tools
  maintaining it. memo never prints one.
- **Memo reference**: how one memo names another, in its own store or in
  an imported one.
- **Encoding**: a way of writing stores down. An encoding maps every
  part of this model to its own form. It may add rules of its own, and
  keeps all of this spec's.

A store that is valid in one encoding means the same in another that
can write it: converting a store between encodings changes no meaning.

## Principle

A store is rejected only for what is ambiguous or harmful. What is
merely pointless, such as a memo with no *filters*, is valid and left
to a linter. An encoding follows the same principle for its own rules.

## Versions

A version is `MAJOR.MINOR`, numbered as the query language's are (query
language, Versions): a new major version for incompatible changes, a new
minor version for additions, no new number for corrections that change
no meaning.

1. Within a major version, a new minor version only widens what is
   valid: a store valid under 1.1 is valid under 1.4, with the same
   meaning. Anything else needs a new major version.
2. A store states three versions: the oldest model version it needs,
   the oldest query language version its *filters*, and the query
   language's lookups in its instructions, need, and the oldest output
   version its instructions were written for (output, Version). An
   implementation that doesn't support one of those major versions, or
   supports only an older minor version, rejects the store (Problems,
   `version`).
3. An encoding has versions of its own, numbered the same way. Each
   encoding version encodes exactly one model version and says which;
   several encoding versions may encode the same one. A store states
   its model version by stating its encoding version.

## Store properties

| Property | Required | Value |
|---|---|---|
| model version | yes | The oldest model version the store needs (Versions). |
| query version | yes | The oldest query language version the store needs (Versions). |
| output version | yes | The oldest output version its instructions were written for (Versions). |
| name | no | The store's name. |
| description | no | What the store holds, as prose. memo never prints it. |
| imports | no | Zero or more imports (Imports). |
| definitions | no | Zero or more definitions (Definitions). |

### Name

The name identifies the store wherever it is loaded; nothing resolves
it to a location. A store without a name can't be imported. Two loaded
stores with the same name are a problem (Problems, `duplicate-store`).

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

### Imports

An import names another store by its name, under an alias.

1. An alias is given explicitly or deduced. The deduced alias is the
   name's last element up to its first dot: `best-practices` for
   `github.com/example/handbook/best-practices.memo`,
   `foo` for `foo.bar.memo`. No element of a name starts with a dot, so
   it is never empty.
2. An explicit alias is one or more bytes other than line feed (0x0A)
   and carriage return (0x0D), and doesn't start with `@` (0x40). It may
   contain `/` (Memo references).
3. Two imports with the same alias, deduced or not, are a problem. So
   are two imports of the same name.
4. An import names a store; it never loads one. An import that no loaded
   store's name satisfies is valid, and a problem (Problems, `import`).

### Definitions

A definition describes a *name* or a value of one, as one line of
prose. Definitions of *names* are mostly of *facets*, definitions of
values mostly of *terms* (query language, Model).

1. A definition is of a query-language *name*, or of a value of one. A
   *name* that starts with `@` belongs to an extension (query language,
   Extensions) and can't be defined here; the extension defines it.
2. A definition contains no line feed (0x0A) or carriage return (0x0D).
3. A *name*, or a value, may have several definitions. Their order is
   the order the store gives them.
4. A value is written as in an `=` *constraint* of a *filter*, escapes,
   globs and sets included. A set defines each of its members.
5. A definition defines the value it is written as: the same bytes once
   escapes are removed, with the same ones special to a glob. A
   definition of `repo=example/*` defines the glob, not the repos
   it matches.
6. A store may define *names* and values its own *filters* don't use,
   and a store with only definitions is valid.

## Memo properties

### Slug

A slug contains no `/` (0x2F), line feed (0x0A) or carriage return
(0x0D). Every other byte is the author's choice, and two slugs are the
same only if their bytes are. An encoding may restrict slugs further.

### Pragmas

| Pragma | Repeats | Value |
|---|---|---|
| filter | yes | A query-language *filter*. |
| before | yes | A *memo reference* to a memo whose instructions this memo's come before. |
| after | yes | A *memo reference* to a memo whose instructions this memo's come after. |
| state | no | `enabled` or `disabled`. Absent means `enabled`. |

1. A memo's *filters* are ORed (query language, Matching 1). No filter
   means zero *filters*, an empty disjunction: the memo never matches.
2. A *filter* is one line, as the query language writes it.
3. How memo orders instructions through `before` and `after`, and what
   it does with a disabled memo, is the output spec's (output, Model and
   Order).

### Annotations

| Annotation | Repeats | Value |
|---|---|---|
| rationale | yes | Why the instructions exist, as prose. |

### Instructions

The text memo prints for the memo, in any form: prose, Markdown, YAML
or anything else. It has no leading or trailing blank lines; an
encoding trims them. Absent means empty.

### Extension properties

A store or a memo may carry properties whose keys start with `@`. They
belong to whoever uses them, and memo ignores them. Whether one repeats
is up to whoever uses it. An extension property's value may be a *memo
reference*; it resolves as any other does.

## Memo references

1. A bare slug refers to the memo with that slug in the referring memo's
   own store.
2. `ALIAS/SLUG` refers to the memo SLUG in the store imported as ALIAS.

Slugs can't contain `/`, so a *memo reference* without one is a bare
slug, and in one with a `/`, the last `/` separates the alias from the
slug (`company/team/errors`: alias `company/team`, slug `errors`).

A *memo reference* that resolves to no memo is valid: a store may refer
to memos in stores the caller didn't load. Finding such references is
left to a linter (Linting 3).

## Memo order

A store orders its memos. How is the encoding's. A memo may have no
place in the order; the order matters only where a processor uses it.

## Problems

A processor that finds a problem in a store leaves out the part of it
the table names, reports the problem by its name, and uses the rest.
Every rule this spec calls a problem is one. Leaving a part out only
ever removes instructions from what memo prints: it never adds one or
changes what one says. An encoding names the problems its own rules
add, under the same terms.

| Problem | Rule | Left out |
|---|---|---|
| `version` | A version is missing, malformed or one the processor doesn't support (Versions). | The store. |
| `store` | Any other broken store property. | The property. A store whose name is left out is unnamed. |
| `duplicate-store` | A store has the same name as one before it in store order. | The later store. |
| `pragmas` | A broken pragma. | The memo. A broken filter leaves out only that *filter*, since *filters* are ORed. |
| `property` | A broken import, definition or annotation. | The property. Imports sharing an alias or a name are all left out. |
| `import` | An import that no loaded store satisfies (Imports). | Nothing; *memo references* through it resolve to nothing, and the definitions the store relies on from it are missing. |

A broken property is one with a value its rules reject, a property this
spec doesn't define, or one that doesn't repeat given twice.

A problem's detail names the store by its name, or, for an unnamed
store, however the processor locates it, then the memo or property.
How problems are shown is the output spec's (output, Reports).

## Linting

Valid but likely mistakes, which this spec leaves to linters:

1. A memo with no filter, which never matches.
2. A memo with no instructions, or empty ones.
3. A *memo reference* that resolves to no memo.
4. A *name* or value with an empty definition.
5. A definition of a *name* or value no loaded *filter* uses, and a
   *name* or value used by a *filter* that no loaded store defines.
