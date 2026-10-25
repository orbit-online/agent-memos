# memo store model

Version: model 1.0. Status: draft. This spec is normative: an
implementation that disagrees with it is wrong. A rule is stated in the
indicative. The word "may" grants a permission. Text labelled
Informative states no requirement.

This spec specifies what a store contains and the meaning of its
contents, whatever the store is stored in. The query language
([query-language.md](query-language.md)) specifies the meaning of a
memo's filters. The output spec ([output.md](output.md)) specifies what
an implementation prints. An encoding specifies how a store is stored:
[encodings/txtar.md](encodings/txtar.md) defines one.

## Model

- **Store**: zero or more memos and the store's own properties: its
  versions, name, description, imports, types, definitions and value
  sources.
- **Memo**: a memo as the query language defines it, with a slug,
  pragmas and annotations. Its filters are its `filter` pragmas
  ([Pragmas](#pragmas)).
- **Slug**: the name of a memo, unique within its store.
- **Pragma**: a property of a memo that an implementation acts on: its
  filters, its place relative to other memos, whether it is enabled.
- **Annotation**: a property of a memo for the people and tools
  maintaining it. An implementation never prints one.
- **Memo reference**: how a memo or a store names a memo ([Memo
  references](#memo-references)).
- **Encoding**: a form stores are stored in. An encoding maps every
  part of this model to its own form. It conforms to every rule of this
  spec. It may add rules of its own.
- **Blank line**: a line that is empty or contains only spaces (0x20)
  and tabs (0x09).

A store that is valid in one encoding has the same meaning in another
that can store it: converting a store between encodings changes no
meaning.

## Principle

This spec's rules reject a store, or a part of one, only for what is
ambiguous or harmful. What is merely pointless, such as a memo with no
filters, is valid. A linter may check for it. An encoding's rules
reject only on the same grounds.

## Versions

Versions are numbered as the Numbering spec
([numbering.md](numbering.md)) specifies. A store's store model version
and query language version are determined by its memo version
([versions, Memo versions](versions.md#memo-versions)).

1. A store has the same meaning across minor versions when it contains
   the same memos with the same properties and has the same problems.
2. The lookups in a memo's instructions are written in the store's
   query language version.
3. A store's types, definitions and static values are read at the
   query language version the implementation implements.

## Store properties

| Property | Required | Value |
|---|---|---|
| memo version | yes | The memo version of the store ([versions, What a store states](versions.md#what-a-store-states)). |
| output version | yes | The output version of the store ([versions, What a store states](versions.md#what-a-store-states)). |
| name | yes | The store's name. |
| description | no | What the store contains, as prose. An implementation never prints it. |
| imports | no | Zero or more imports ([Imports](#imports)). |
| types | no | Zero or more types of attribute names ([Types](#types)). |
| definitions | no | Zero or more definitions ([Definitions](#definitions)). |
| static values | no | Zero or more attributes ([Value sources](#value-sources)). |
| injectors | no | Injectors for operating systems ([Injectors](#injectors)). |
| scripts | no | Zero or more named files an injector can run ([Injectors](#injectors)). |

### Name

The name identifies the store. Nothing resolves it to a location. Two
stores with the same name are a problem ([Problems](#problems),
`duplicate-store`).

A name is one or more bytes other than line feed (0x0A) and carriage
return (0x0D). Two names are the same only if their bytes are.

### Imports

An import names another store by its name. An import of a name no store
has is a problem ([Problems](#problems), `import`).

### Types

A type assigns an attribute name one of the query language's types
([query language, Types](query-language.md#types)). A store types an
attribute name at most once. An attribute name that starts with `@`
has no type in a store: its extension assigns it one ([query language,
Extensions](query-language.md#extensions)).

A definition of an attribute name ([Definitions](#definitions)), or an
attribute from the value sources of its store ([Value
sources](#value-sources)), whose attribute name the store doesn't type
is a problem ([Problems](#problems), `untyped`). A definition of a value
needs no type.

### Definitions

A definition describes an attribute name or a value of one, as one line
of prose.

1. An attribute name that starts with `@` belongs to an extension
   ([query language, Extensions](query-language.md#extensions)). A store
   may define it or its values like any other.
2. A definition contains no line feed (0x0A) or carriage return (0x0D).
3. A store defines an attribute name at most once, and values that
   read the same ([query language, Filters](query-language.md#filters))
   at most once ([Problems](#problems), `duplicate-property`).
4. A value is in filter notation ([query language,
   Filters](query-language.md#filters)), so it may be a glob or a set. A
   set defines each of its members. Whether a value fits the type of
   its attribute name is checked after merging stores, as 5 specifies.
5. The value a definition defines is checked against the type of its
   attribute name as the value of an `=` constraint is ([query language,
   Types](query-language.md#types)): `priority=high` and `priority=*`
   don't fit a `number`. A definition of a value that would be a problem
   as the value of an `=` constraint is broken ([Problems](#problems),
   `property`).
6. A definition defines the value it is written as ([query language,
   Filters](query-language.md#filters)): a definition of
   `repo=example/*` defines the glob, not the repos it matches.

## Memo properties

### Slug

A slug contains no `/` (0x2F), line feed (0x0A) or carriage return
(0x0D). Every other byte is the author's choice. Two slugs are the
same only if their bytes are. An encoding may restrict slugs further.

### Pragmas

| Pragma | Repeats | Value |
|---|---|---|
| `filter` | yes | A query-language filter. |
| `before` | yes | A memo reference: the memo to order this memo before ([output, Order](output.md#order)). |
| `after` | yes | A memo reference: the memo to order this memo after ([output, Order](output.md#order)). |
| `state` | no | `enabled` or `disabled`. A memo without a `state` pragma is enabled. |

1. A memo's filters are ORed ([query language, Covers
   1](query-language.md#covers)). They are ordered as in the store.
2. Memos that are neither absent ([Absent memos](#absent-memos)) nor
   omitted ([Problems](#problems)) are ordered by their pragmas. Memos
   whose `before` and `after` pragmas place each before the other,
   directly or through other such memos, form a **cycle**. A memo is
   **ordered before** another when it has a `before` pragma referring to
   the other, or the other has an `after` pragma referring to it,
   directly or through other such memos, unless the two are in one
   cycle.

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
- an extension's rule makes it absent.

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

A memo reference is **qualified** when it names the store the memo is
in, and **unqualified** when it names only a slug. An unqualified memo
reference refers to a memo in the store that contains it.

A memo reference that resolves to no memo is valid.

## Memo order

A store orders its memos. Each encoding specifies how they are ordered.
The implementation orders its stores. The **store order** is
the order of the memos across stores: stores in that order, and the
memos of one store as the store orders them. It is never derived from
slugs or store names.

## Injected attributes

A call's injected attributes ([query language,
Model](query-language.md#model)) and the types of its attribute names
come from the stores. The implementation assigns no
type and injects no attribute of its own, except through an extension
([query language, Extensions](query-language.md#extensions)).

### Value sources

A store has two value sources: its static values and its injector. A
store's injected attributes are every attribute from either of them.
Several attributes with the same attribute name are alternatives ([query
language, Covers 3](query-language.md#covers)).

- A **static value** is an attribute written in the store.
- An **injector** is a program the implementation runs, with its
  arguments, to obtain attributes ([Injectors](#injectors)).

### Injectors

A store may have an injector for Linux, for macOS, for Windows, for
every operating system but Windows, and for any operating system. The
implementation runs at most one injector of a store. It runs the first
of these that the store has:

- the injector for the operating system the implementation runs on;
- the injector for every operating system but Windows, except on
  Windows;
- the injector for any operating system.

1. An injector's program is a script the store carries, or else the
   program the operating system finds for its name as a command. A
   store carries zero or more scripts, each a named file.
   - Except on Windows, a script names its interpreter in a first line
     that starts with `#!`, which the operating system reads.
   - On Windows, the extension of the name of the script selects the
     interpreter: `.ps1` runs under PowerShell, `.cmd` and `.bat` under
     `cmd.exe`.
   - A script without its interpreter selected so can't start, and its
     injector fails (6).

   The implementation runs the program without a shell.
2. The injector inherits the implementation's environment, with these
   variables added:
   - `MEMO_TRANSPORT`: the transport the call came through ([query
     language, Model](query-language.md#model)), `cli` for a command
     line and `mcp` for the Model Context Protocol. The implementation
     names any other transport.
   - `MEMO_MCP_META`: for a call through the Model Context Protocol at
     protocol version 2026-07-28 or later, the call's `_meta` object as
     JSON. It contains the client's name and version.
3. The injector writes its attributes to standard output, one line each,
   in raw form ([query language,
   Notifications](query-language.md#notifications)). One carriage return
   (0x0D) right before the line feed is dropped. A blank line
   ([Model](#model)) is skipped.
4. A line without `=`, or with an attribute name the query language
   can't read ([query language, Filters](query-language.md#filters),
   `name`), is the problem `injector`, with the line as its detail. A
   line whose attribute name starts with `@` belongs to its extension.
   Without the extension, the line is ignored and not reported.
5. A line `NAME=PROBLEM DETAIL` on standard error is the problem
   PROBLEM, with a detail that names the store, the attribute name NAME
   and DETAIL. Any other text on standard error is one `injector`
   problem with that text as its detail, also when the injector
   succeeds.
6. An injector **fails** when it exits with a status other than zero,
   when it can't start, or when it runs past the implementation's time
   limit. The implementation chooses the time limit. A failed injector
   injects no attributes, not even those it wrote. Its failure is the
   problem `injector`, with a detail that says why.
7. The implementation may refuse to run a store's injector. A refused
   injector injects no attributes. Each refusal is the problem
   `refused`. A refusal never depends on the name a store states, since
   any store can state any name.

## Merging stores

Several attributes from one store, or from the call, may have the same
attribute name. Stores are therefore merged per attribute name: all of a
notification's attributes with one attribute name come from one store,
or from the call.

1. A store **claims** each attribute name it types ([Types](#types)),
   whether or not its value sources have an attribute with it. A store
   with a `mistyped` type ([Problems](#problems)) still claims the
   attribute name, which then matches nothing.
2. The **last claimant** of an attribute name is the last store that
   claims it, in store order ([Memo order](#memo-order)). The type of
   the attribute name, its definition and its injected attributes are
   those of the last claimant. Earlier stores' types, definitions and
   attributes for that attribute name are ignored. When the last
   claimant has no attribute with that attribute name, the notification
   has none from any store, also when the injector of the last claimant
   failed or was refused.
3. An attribute name that no store claims has the type `string`.
4. The call's explicit attributes are merged last, and have no type or
   definition. For each attribute name the call passes, the explicit
   attributes with that attribute name replace the injected attributes
   of the last claimant. A malformed explicit attribute whose attribute
   name can be read ([query language, Notifications
   5](query-language.md#notifications)) replaces them too.
5. A definition of a value doesn't make its store claim the attribute
   name. Definitions of values are merged per attribute name and value:
   a store's definition of a value replaces an earlier store's
   definition of a value that reads the same ([query language,
   Filters](query-language.md#filters)). When a store claims an
   attribute name with a type other than that of the previous store
   that claims it, the earlier stores' definitions of its values are
   ignored.
6. A store that claims an attribute name with a type other than that of
   the previous store that claims it is a problem (`retyped`). A
   definition that replaces an earlier store's definition (2, 5) and
   differs from it in any byte is a problem (`redefined`).

## Problems

An implementation that finds a problem in a store omits the part the
table names, reports the problem by its name, and uses the rest. This
section applies to every rule this spec calls a problem. Omitting a
memo, a filter, an attribute, a type or a store only ever removes
instructions from what the implementation prints: it never adds one or
changes the text of one. An encoding or the Versions spec names the
problems its own rules add. This section applies to them.

A store omitted as a whole participates in neither `duplicate-store`
nor imports.

A **broken property** is one with a value its rules reject, or a
property this spec doesn't define, other than an extension property
([Extension properties](#extension-properties)). When a property that
doesn't repeat is stated more than once, the implementation uses the
last occurrence. Earlier occurrences are not checked.

| Problem | Rule | Omitted |
|---|---|---|
| `store` | A missing or broken name, a broken description, or a store property this spec doesn't define, other than an extension property ([Extension properties](#extension-properties)). | The property. For a missing or broken name, the store as a whole. |
| `duplicate-store` | A store has the same name as one before it in store order ([Memo order](#memo-order)). | The later store. |
| `pragmas` | A broken pragma, including a filter with a problem under the query language ([query language, Model](query-language.md#model)), or a memo property this spec doesn't define, other than an extension property. | The memo. For a broken filter, only that filter is omitted, since filters are ORed. |
| `property` | A broken import, definition, injector, script or annotation. | The property. |
| `duplicate-property` | A property that doesn't repeat is stated more than once. | Nothing. |
| `import` | An import of a name no store has ([Imports](#imports)). | Nothing. A qualified memo reference to a store of that name resolves to nothing. |
| `mistyped` | A type the implementation can't read: malformed, or a type it doesn't know ([Types](#types)). | Every filter that constrains the attribute name, and every attribute with it. The store still claims the attribute name. |
| `untyped` | A definition of an attribute name, or an attribute, whose attribute name its store doesn't type ([Types](#types)). | The definition or the attribute. |
| `retyped` | A store types an attribute name differently from the previous store that claims it ([Merging stores 6](#merging-stores)). | Nothing. |
| `redefined` | A definition replaces an earlier store's definition that differs from it ([Merging stores 6](#merging-stores)). | Nothing. |
| `injector` | An injector fails, writes a line to standard output that isn't an attribute, or writes text to standard error that isn't a problem line ([Injectors 4 to 6](#injectors)). | For a failure, the injector's attributes. For a line on standard output, the line. Otherwise nothing. |
| `refused` | The implementation refuses to run an injector ([Injectors 7](#injectors)). | The injector's attributes. |
| `cycle` | A cycle ([Pragmas 2](#pragmas)). | Nothing. |

The detail of a problem names the store, then the memo or property. For
a `cycle` problem, it names every memo of the cycle by its store and
slug, in store order. For a `retyped` or `redefined` problem, it names
both stores. A detail names a store by its name, or, for an
unnamed store, by where the implementation found it. The output spec
specifies how problems are shown ([output, Reports](output.md#reports)).

## Linting

Valid but likely mistakes, which linters may check:

1. A memo with no filter, which never matches.
2. A memo whose instructions make it absent ([Absent
   memos](#absent-memos)).
3. A memo reference that resolves to no memo.
4. An attribute name or value with an empty definition.
5. A definition of an attribute name or value no filter uses, and an
   attribute name or value used by a filter that no store defines.
6. A store whose memo version is older than that of a store it imports.
7. A store with an injector for any operating system beside injectors
   for Windows and for every operating system but Windows: it never
   runs.
8. A `version` value in a store, in a filter, a definition or a static
   value, whose release components don't all start with a digit
   ([query language, `version`](query-language.md#version)).
9. A memo whose `before` or `after` pragma refers to itself.
