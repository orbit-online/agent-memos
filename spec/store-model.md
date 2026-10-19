# memo store model

Version: model 1.0. Status: draft. This spec is normative: an
implementation that disagrees with it is wrong. Sections marked **Open**
have no agreed text yet.

This spec says what a store holds and what it means, whatever it is
stored in. What a memo's *filters* mean is the query language's
([query-language.md](query-language.md)); what an implementation
prints is the output spec's ([output.md](output.md)). How a store is
written down is an encoding's: [encodings/txtar.md](encodings/txtar.md)
defines one. An implementation may store memos in another encoding, a
database for instance, and still follow this spec and the other two.
How an implementation loads stores and evaluates calls is not part of
this spec, beyond what it leaves out of a broken store (Problems).

The spec exists so that a store means the same in every implementation
that follows it. Each store states the versions it was written for
([versions.md](versions.md)), so migrating it to a newer version has a
known source and target and can be left to tools.

## Model

- **Store**: zero or more memos and the store's own properties: its
  versions, name, description, imports and definitions.
- **Memo**: one set of instructions with its *slug*, pragmas and
  annotations.
- **Slug**: the name of a memo, unique within its store.
- **Pragma**: a property of a memo that an implementation acts on: its
  *filters*, its place relative to other memos, whether it is enabled.
- **Annotation**: a property of a memo for the people and tools
  maintaining it. An implementation never prints one.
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

Versions are numbered as [versions.md](versions.md) says. A store's
store model version follows from its memo version (versions.md, Memo
versions).

1. A store has the same meaning across minor versions when it holds the
   same memos with the same properties and has the same problems.

## Store properties

| Property | Required | Value |
|---|---|---|
| memo version | yes | The oldest memo version the store needs (versions.md). |
| output version | yes | The oldest output version its instructions were written for (versions.md). |
| name | no | The store's name. |
| description | no | What the store holds, as prose. An implementation never prints it. |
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
4. An import names a store; it never loads one. An import of a name no
   loaded store has is a problem that leaves the store usable (Problems,
   `import`).

### Definitions

A definition describes a *name* or a value of one, as one line of
prose. Definitions of *names* are mostly of *facets*, definitions of
values mostly of *terms* (query language, Model).

1. A definition is of a query-language *name*, or of a value of one. A
   *name* that starts with `@` belongs to an extension (query language,
   Extensions) and can't have a definition here; the extension says what
   it means.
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

1. A memo's *filters* are ORed (query language, Matching 1). Their order
   is the order the store gives them. No filter means zero *filters*, an
   empty disjunction: the memo never matches.
2. A *filter* is one line, as the query language writes it.
3. How an implementation orders instructions through `before` and
   `after`, and what it does with a disabled memo, is the output spec's
   (output, Model and Order).

### Annotations

| Annotation | Repeats | Value |
|---|---|---|
| rationale | yes | Why the instructions exist, as prose. |

### Instructions

The text an implementation prints for the memo, in any form: prose,
Markdown, YAML or anything else. A blank line is one that is empty or
holds only spaces (0x20) and tabs (0x09). The instructions have no
leading or trailing blank lines (an encoding trims them) and don't end
in a line feed. Absent means empty.

A memo with empty instructions is absent from answers: it is in no
answer to a *lookup*, its *filters* are never listed, its `before` and
`after` pragmas order nothing, and a *memo reference* to it resolves to
no memo. Nothing else about it changes: it is still checked for
problems, and its slug is still taken.

### Extension properties

A store or a memo may carry properties whose keys start with `@`. They
belong to whoever uses them, and an implementation ignores them.
Whether one repeats is up to whoever uses it. An extension property's
value may be a *memo reference*; it resolves as any other does.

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

A store orders its memos. How is the encoding's.

## Problems

An implementation that finds a problem in a store leaves out the part
of it the table names, reports the problem by its name, and uses the
rest.
Every rule this spec calls a problem is one. Leaving a part out only
ever removes instructions from what the implementation prints: it never
adds one or changes what one says. An encoding names the problems its own rules
add, under the same terms.

| Problem | Rule | Left out |
|---|---|---|
| `version` | A version is missing or malformed, or the implementation rejects the store for its versions (versions.md, Reading a store). | The store. |
| `version` | The store's memo version is a newer minor than the implementation supports (versions.md, Reading a store). | Nothing. |
| `version` | A *lookup* in a memo's instructions is one the implementation can't read (query language, Versions 4). | The memo. |
| `store` | A broken name or description. | The property. A store whose name is left out is unnamed. |
| `duplicate-store` | A store has the same name as one before it in store order (output, Order 5). | The later store. |
| `pragmas` | A broken pragma. | The memo. A broken filter leaves out only that *filter*, since *filters* are ORed. |
| `property` | A broken import, definition or annotation. | The property. Imports sharing an alias or a name are all left out. |
| `import` | An import of a name no loaded store has (Imports). | Nothing; *memo references* through it resolve to nothing, and the definitions the store relies on from it are missing. |

A broken property is one with a value its rules reject, a property this
spec doesn't define, or one that doesn't repeat given twice. When a
property that doesn't repeat is given twice, every occurrence is left
out.

A problem's detail names the store by its name, or, for an unnamed
store, however the implementation locates it, then the memo or property.
How problems are shown is the output spec's (output, Reports).

## Linting

Valid but likely mistakes, which this spec leaves to linters:

1. A memo with no filter, which never matches.
2. A memo with no instructions, or empty ones.
3. A *memo reference* that resolves to no memo.
4. A *name* or value with an empty definition.
5. A definition of a *name* or value no loaded *filter* uses, and a
   *name* or value used by a *filter* that no loaded store defines.
6. A store whose memo version is older than that of a store it imports.
