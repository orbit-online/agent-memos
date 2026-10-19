# memo versions

Status: draft. This spec is normative: an implementation that disagrees
with it is wrong. It has no version of its own; each row of its table
(Memo versions) is a memo version.

This spec says how the specs are versioned, which versions a store
states, and what an implementation does with a store whose versions
differ from its own. The specs it covers are the query language
([query-language.md](query-language.md)), the store model
([store-model.md](store-model.md)), the output spec
([output.md](output.md)), and each encoding, such as txtar
([encodings/txtar.md](encodings/txtar.md)).

## Numbering

A version is `MAJOR.MINOR`, two decimal numbers without leading zeros,
numbered as HTTP's are
([RFC 9110, section 2.5](https://www.rfc-editor.org/rfc/rfc9110.html#section-2.5)):
a new major version for incompatible changes, a new minor version for
additions. Corrections to the text that change no meaning get no new
number.

Within a major version, a new minor version only widens what is valid:
what is valid under 1.1 is valid under 1.4, with the same meaning.
Anything else needs a new major version. Each spec says what the same
meaning is for what it defines.

## What a store states

1. **Memo version**: the oldest memo version the store needs. A memo
   version names one store model version and one query language version
   (Memo versions).
2. **Output version**: the oldest output version its instructions were
   written for (output, Version).
3. **Encoding version**: the oldest version of its encoding the store
   needs, as that encoding defines it.

How a store states them is its encoding's.

## Memo versions

| Memo | Store model | Query language |
|---|---|---|
| 1.0 | 1.0 | 1.0 |

1. A new minor version of the store model or the query language gets a
   new minor memo version, and a new major version of either gets a new
   major memo version.
2. A row, once published, never changes.

## Reading a store

1. An implementation that doesn't support the store's memo major
   version or output major version rejects the store.
2. An implementation that supports an older minor memo version of the
   same major uses the store. Whatever in it the implementation can't
   read is a problem, and left out as the store model says (store
   model, Problems), so a newer minor only ever removes instructions.
   The store also gets a `version` problem, which leaves out nothing,
   so the user learns that the implementation needs upgrading.
3. An implementation that prints only an older minor output version
   rejects the store. Instructions written for a newer minor may rely
   on output an older version never prints, and the reader can't tell
   from the answer that anything is missing.
4. An implementation that can't read the store's encoding version
   rejects the store, a newer minor version included. An older parser
   can misread syntax it doesn't know, which changes what the store
   means instead of only removing instructions.
5. A rejected store is left out as a whole, with a `version` problem
   (store model, Problems).

A *notification* states no version: it is read at the implementation's
own (query language, Versions).
