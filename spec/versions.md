# memo versions

Status: draft. This spec is normative: an implementation that disagrees
with it is wrong. A rule is stated in the indicative. The word "may"
grants a permission. Text labelled Informative states no requirement.
This spec has no version. Each row of its table ([Memo
versions](#memo-versions)) is a memo version.

This spec specifies how the specs are versioned, which versions a store
states, and what an implementation does with a store whose versions
differ from the versions of the implementation. The specs it covers are
the query language ([query-language.md](query-language.md)), the store
model ([store-model.md](store-model.md)), the output spec
([output.md](output.md)), and each encoding, such as txtar
([encodings/txtar.md](encodings/txtar.md)). The Numbering spec
([numbering.md](numbering.md)) specifies how versions are numbered.

## What a store states

- **Memo version**: the oldest memo version the store needs. A memo
  version names one store model version and one query language version
  ([Memo versions](#memo-versions)).
- **Output version**: the oldest output version its instructions were
  written for ([output, Versions](output.md#versions)).
- **Encoding version**: the oldest version of its encoding the store
  needs, as that encoding defines it.

A store's encoding specifies how the store states them.

## Memo versions

| Memo | Store model | Query language |
|---|---|---|
| 1.0 | 1.0 | 1.0 |

1. A new minor version of the store model or the query language
   requires a new minor memo version. A new major version of either
   requires a new major memo version.
2. A row, once published, never changes.

## Reading a store

1. An implementation rejects a store whose memo version or output
   version is missing or malformed. An implementation that doesn't
   support the store's memo major version or output major version
   rejects the store.
2. An implementation that supports only older minor memo versions of the
   same major uses the store, unless 1, 3 or 4 rejects it. Every part of
   the store that the implementation can't read is a problem and is
   omitted as the store model specifies ([store model,
   Problems](store-model.md#problems)), so a newer minor only ever
   removes instructions. The store also has a `version` problem, for
   which nothing is omitted, so the user learns that the implementation
   needs upgrading.
3. An implementation that prints only an older minor output version
   rejects the store. Instructions written for a newer minor can rely
   on output an older version never prints. The reader can't tell from
   the answer that anything is missing.
4. An implementation that can't read the store's encoding version
   rejects the store. This applies to a newer minor encoding version
   too. An older parser can misread syntax added after its version. A
   misreading changes the meaning of the store instead of only removing
   instructions.
5. A rejected store is omitted as a whole, with a `version` problem
   ([Problems](#problems)).

## Problems

This spec adds one problem to those of the store model ([store model,
Problems](store-model.md#problems)).

| Problem | Rule | Omitted |
|---|---|---|
| `version` | A version is missing, malformed or unsupported ([Reading a store](#reading-a-store)). | The store. For a newer minor memo version ([Reading a store 2](#reading-a-store)): nothing. |
