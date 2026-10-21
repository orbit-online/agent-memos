# memo store model

Version: model 1.0. Status: draft. This spec is normative: an
implementation that disagrees with it is wrong. A rule is stated in the
indicative. The word "may" grants a permission. Text labelled
Informative or Suggested states no requirement.

This spec specifies what a store contains and the meaning of its
contents, whatever the store is stored in. The query language
([query-language.md](query-language.md)) specifies the meaning of a
memo's filters. The output spec ([output.md](output.md)) specifies what
an implementation prints. An encoding specifies how a store is written
down: [encodings/txtar.md](encodings/txtar.md) defines one. This spec
doesn't specify how an implementation loads stores and evaluates calls,
except for what the implementation omits from a broken store
([Problems](#problems)).

## Model

- **Store**: zero or more memos and the store's own properties: its
  versions, name, description, imports and definitions.
- **Memo**: a memo as the query language defines it, with a slug,
  pragmas and annotations. Its filters are its `filter` pragmas
  ([Pragmas](#pragmas)).
- **Slug**: the name of a memo, unique within its store.
- **Pragma**: a property of a memo that an implementation acts on: its
  filters, its place relative to other memos, whether it is enabled.
- **Annotation**: a property of a memo for the people and tools
  maintaining it. An implementation never prints one.
- **Memo reference**: how one memo names another, in its own store or in
  an imported one.
- **Encoding**: a way of writing stores down. An encoding maps every
  part of this model to its own form. It conforms to every rule of this
  spec. It may add rules of its own.

A store that is valid in one encoding has the same meaning in another
that can write it: converting a store between encodings changes no
meaning.

## Principle

A store is rejected only for what is ambiguous or harmful. What is
merely pointless, such as a memo with no filters, is valid. A linter
may check for it. An encoding applies the same principle to its
own rules.

## Versions

Versions are numbered as the versions spec ([versions.md](versions.md))
specifies. A store's store model version is determined by its memo
version ([versions, Memo versions](versions.md#memo-versions)).

1. A store has the same meaning across minor versions when it contains
   the same memos with the same properties and has the same problems.

## Store properties

| Property | Required | Value |
|---|---|---|
| memo version | yes | The oldest memo version the store needs (versions). |
| output version | yes | The oldest output version its instructions were written for (versions). |
| name | no | The store's name. |
| description | no | What the store contains, as prose. An implementation never prints it. |
| imports | no | Zero or more imports ([Imports](#imports)). |
| definitions | no | Zero or more definitions ([Definitions](#definitions)). |

### Name

The name identifies the store wherever it is loaded. Nothing resolves it
to a location. A store without a name can't be imported. Two loaded
stores with the same name are a problem ([Problems](#problems),
`duplicate-store`).

A name, in [ABNF](https://www.rfc-editor.org/rfc/rfc5234). Its terminal
values are bytes, the character encoding that RFC 5234 section 2.4
delegates to the specification using it:

```abnf
store-name = first *( "/" element )
first      = 1*( %x61-7A / DIGIT / "-" / "." / %x80-FF )
element    = 1*( ALPHA / DIGIT / "-" / "." / "_" / "~" / %x80-FF )
```

A name splits at each `/` into its **elements**.

1. The first element contains a dot and doesn't start with `-`.
2. No element starts or ends with `.`.
3. The name ends in `.memo`.
4. Two names are the same only if their bytes are, as with slugs.

The first element is by convention a domain the store's author
controls, which keeps names unique without a registry.

### Imports

An import names another store by its name, under an alias.

1. An alias is written explicitly or deduced. The **deduced alias** is the
   name's last element up to its first dot: `best-practices` for
   `github.com/example/handbook/best-practices.memo`,
   `foo` for `foo.bar.memo`. No element of a name starts with a dot, so
   a deduced alias is never empty.
2. An explicit alias is one or more bytes other than line feed (0x0A)
   and carriage return (0x0D). An import whose alias starts with `@`
   (0x40) belongs to an extension, as an extension property does
   ([Extension properties](#extension-properties)). An implementation
   without that extension ignores the import. Rules 3 and 4 don't apply
   to it.
3. Two imports with the same alias, deduced or not, are a problem. So
   are two imports of the same name.
4. An import names a store. It never loads one. An import of a name no
   loaded store has is a problem ([Problems](#problems), `import`). The
   store remains usable.

### Definitions

A definition describes an attribute name or a value of one, as one line
of prose. Definitions of attribute names are mostly of facets,
definitions of values mostly of terms ([query language,
Model](query-language.md#model)).

1. An attribute name that starts with `@` belongs to an extension
   ([query language, Extensions](query-language.md#extensions)). A store
   may define it or its values like any other.
2. A definition contains no line feed (0x0A) or carriage return (0x0D).
3. An attribute name, or a value, may have several definitions. They
   are ordered as in the store.
4. A value is written as in an `=` constraint of a filter, escapes,
   globs and sets included. It isn't checked against its attribute
   name's type, so it may be a glob whatever the type. A set defines
   each of its members.
5. A definition defines the value it is written as ([query language,
   Grammar](query-language.md#grammar)): a definition of
   `repo=example/*` defines the glob, not the repos it matches.
6. A store may define attribute names and values its own filters don't
   use. A store with only definitions is valid.

## Memo properties

### Slug

A slug contains no `/` (0x2F), line feed (0x0A) or carriage return
(0x0D). Every other byte is the author's choice. Two slugs are the
same only if their bytes are. An encoding may restrict slugs further.

### Pragmas

| Pragma | Repeats | Value |
|---|---|---|
| `filter` | yes | A query-language filter. |
| `before` | yes | A memo reference. The instructions of this memo are ordered before those of the memo it refers to. |
| `after` | yes | A memo reference. The instructions of this memo are ordered after those of the memo it refers to. |
| `state` | no | `enabled` or `disabled`. A memo without a `state` pragma is enabled. |

1. A memo's filters are ORed ([query language, Matching
   1](query-language.md#matching)). They are ordered as in the store.
2. The output spec specifies how an implementation orders instructions
   through `before` and `after` ([output, Order](output.md#order)).

### Annotations

| Annotation | Repeats | Value |
|---|---|---|
| `rationale` | yes | Why the instructions exist, as prose. |

### Instructions

The text an implementation prints for the memo, in any form: prose,
Markdown, YAML or anything else. Missing instructions are empty.

### Absent memos

A memo is **absent** from answers when:

- it is disabled ([Pragmas](#pragmas));
- its instructions are empty or contain only spaces (0x20), tabs (0x09),
  line feeds (0x0A) and carriage returns (0x0D); or
- a rule in a later spec, or an extension's rule, makes it absent.

An absent memo is in no answer to a lookup. Its filters are never
listed. Its `before` and `after` pragmas order nothing. A memo reference
to it resolves to no memo. Nothing else about it changes. It is still
checked for problems. Its slug still counts toward uniqueness within its
store.

## Extension properties

A store or a memo may have properties whose names start with `@`. They
belong to an extension. An implementation without that extension
ignores them. That extension specifies whether one repeats. An extension
property's value may be a memo reference. It resolves as any other memo
reference does.

## Memo references

1. A bare slug refers to the memo with that slug in the referring memo's
   own store.
2. `ALIAS/SLUG` refers to the memo SLUG in the store imported as ALIAS.

Slugs can't contain `/`, so a memo reference without one is a bare
slug. In a memo reference with a `/`, the last `/` separates the alias
from the slug (`company/team/errors`: alias `company/team`, slug `errors`).

A memo reference that resolves to no memo is valid: a store may refer to
memos in stores the caller didn't load. A linter may check for such
references ([Linting 3](#linting)).

## Memo order

A store orders its memos. Each encoding specifies how they are ordered.
The **store order** is the order of the memos across stores: stores in
the order the call lists them (a call parameter, which this spec doesn't
specify), and the memos of one store as the store orders them. It is
never derived from slugs or store names.

## Problems

An implementation that finds a problem in a store omits the part of it
the table names, reports the problem by its name, and uses the rest.
This section applies to every rule this spec calls a problem. Omitting a
part only ever removes instructions from what the implementation prints:
it never adds one or changes the text of one. An encoding or the
versions spec names the problems its own rules add. This section applies
to them.

A store omitted as a whole is not loaded: it participates in neither
`duplicate-store` nor imports.

A **broken property** is one with a value its rules reject, or a
property this spec doesn't define, other than an extension property
([Extension properties](#extension-properties)). When a property that
doesn't repeat is stated more than once, the implementation uses the
last occurrence. Earlier occurrences are not checked.

| Problem | Rule | Omitted |
|---|---|---|
| `version` | A version is missing, malformed or unsupported ([versions, Reading a store](versions.md#reading-a-store)). | The store. For a newer minor memo version ([versions, Reading a store 2](versions.md#reading-a-store)): nothing. |
| `store` | A broken name or description, or a store property this spec doesn't define, other than an extension property ([Extension properties](#extension-properties)). | The property. A store whose name is omitted is unnamed. |
| `duplicate-store` | A store has the same name as one before it in store order ([Memo order](#memo-order)). | The later store. |
| `pragmas` | A broken pragma. | The memo. For a broken filter, only that filter is omitted, since filters are ORed. |
| `property` | A broken import, definition or annotation. | The property. Imports sharing an alias or a name are all omitted. |
| `duplicate-property` | A property that doesn't repeat is stated more than once. | Nothing. |
| `import` | An import of a name no loaded store has ([Imports](#imports)). | Nothing. Memo references through it resolve to nothing. The definitions the store relies on from it are missing. |

A problem's detail names the store, then the memo or property. It names
the store by its name, or, for an unnamed store, by where the
implementation found it. The output spec specifies how problems are
shown ([output, Reports](output.md#reports)).

## Linting

Valid but likely mistakes, which linters may check:

1. A memo with no filter, which never matches.
2. A memo whose instructions make it absent ([Absent
   memos](#absent-memos)).
3. A memo reference that resolves to no memo.
4. An attribute name or value with an empty definition.
5. A definition of an attribute name or value no loaded filter uses, and
   an attribute name or value used by a filter that no loaded store
   defines.
6. A store whose memo version is older than that of a store it imports.
7. A cycle of `before` and `after` pragmas.
