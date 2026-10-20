# Formal models of the specs

[Alloy 6](https://alloytools.org/) models of the specs in `../spec/`.
Each model states the specs' claims as `check` and `run` commands. A
check that holds is a claim Alloy found no counterexample for within its
scope. A check with a counterexample is a claim the spec makes and
breaks.

The models follow the spec as it is, errors included. A command that
fails because of a known spec error carries a `// KNOWN:` comment that
says why.

## Running

```bash
models/check
```

`check` runs every model and prints `ok` or `FAIL` per command. For a
failure it also prints the spec text the command encodes and the
counterexample. Without `alloy6` and `jq` on `PATH`, it re-runs itself
in `nix shell nixpkgs#alloy6 nixpkgs#jq`.

```bash
models/check written_form
```

Runs one model.

```bash
models/check -v query_language
```

Prints the instance of every command, not only of the failures.

```bash
models/check --skip-known
```

Leaves out the commands tagged `// KNOWN:`, for a clean pass over the
rest.

```bash
models/check --slow
```

Also runs the models marked `// SLOW:`, which take minutes to hours.

```bash
nix run nixpkgs#alloy6
```

Opens the Alloy GUI. Open a `.als` file, pick a command under Execute,
and Show draws the instance.

## Models

| Model | Spec | What it covers |
|---|---|---|
| `query_language.als` | query-language.md | Matching, Overlaps and its shortcut, Requirements 4, 6 and 7, Notifications 6 |
| `written_form.als` | query-language.md, output.md | Listing lines, lookups and notification attributes as bytes |
| `output.als` | output.md | Scope 2 to 5: the narrower check, absorption, sameness |
| `listings.als` | output.md | Listings 3 against Requirements 3 |
| `txtar.als` | encodings/txtar.md | The marker-line escape; entry-name problems with `@` entries |
| `versions.als` | versions.md, store-model.md | Reading a store against the `version` problem |
| `store_model.als` | store-model.md | `duplicate-store`'s self-reference, deduced aliases, memo references |
| `paths.als` | query-language.md | The home-directory rewrite against path values and globs |
| `order.als` | output.md | Order 1 to 5 over three blocks and all six orders, against Requirements 3 and 4 |
| `order4.als` | output.md | `order.als`'s checks over four blocks and all 24 orders |
| `problems.als` | store-model.md | Problems' left-out parts against "it never adds one" |
| `reports.als` | output.md | Report lines as printed; telling them from the rest of an answer |
| `listing_lines.als` | output.md | Listings 4: splitting a listing line into text, tags and definition |
| `key_value.als` | encodings/txtar.md | Key-value lines: the key escape, comments, marker lines; the `terms` split |
| `globs.als` | query-language.md | String and path globs against the Globs section's examples |

## Abstractions

A model is only as good as what it leaves out.

- **Values** are atoms. Two values are equal by their type exactly when
  they are the same atom.
- **Ordered types** share one total order over all values.
- **Globs** are atoms that match an arbitrary set of values. They are
  left out of ordered types, as Globs says.
- **Notifications** are relations from attribute names to values.
  Matching is per attribute name, which is what single-valued
  notifications come to, since every constraint names one attribute
  name.
- **Bytes** in `written_form.als` are classes: every byte in a class is
  treated alike by every grammar rule in the model. Tab goes with space,
  `<` and `>` with `=`, `?` with `*`, and `}`, `,`, `[`, `]` with `{`.
- **Clauses** in `output.als` have at most one `=` set constraint, so a
  clause's expansions (Scope 2) are its set's members.
- **Scopes** are small: three or four atoms per signature, sequences of
  up to four bytes. A check that holds says there is no counterexample
  that small.
- **Runs quantify only over the atoms an instance has.** A `run` whose
  predicate says "for all notifications" only covers the notification
  atoms in that instance, so the models state such claims as checks,
  or over values, which every instance has all of.

## Results

Against agent-memos 2ec3b0b.

| Model | ok | failed |
|---|---|---|
| `query_language.als` | 13 | 0 |
| `written_form.als` | 3 | 3 |
| `output.als` | 8 | 0 |
| `listings.als` | 0 | 1 |
| `txtar.als` | 3 | 1 |
| `versions.als` | 1 | 1 |
| `store_model.als` | 4 | 0 |
| `paths.als` | 2 | 1 |
| `order.als` | 6 | 1 |
| `order4.als` | 4 | 1 |
| `problems.als` | 1 | 3 |
| `reports.als` | 3 | 2 |
| `listing_lines.als` | 1 | 2 |
| `key_value.als` | 2 | 0 |
| `globs.als` | 13 | 0 |

Failures, each a spec problem:

1. `written_form` `listedNameFitsLookup`: an attribute name with a
   backtick is valid in a filter but can't be written in a lookup, so
   Listings 2's "can therefore be copied into a lookup" fails for it.
2. `written_form` `listedValueGivesAttribute`: a filter value starting
   with an escaped operator byte (`\!`) is listed as `\!`. A lookup
   reads that as `!`, which Notifications makes malformed.
3. `written_form` `verbatimIntoCall`: not a spec claim, but a design
   goal. Every escaped byte makes a listing line differ from the
   attribute a call needs.
4. `listings` `listingOrderIsDetermined`: two filters of one memo share
   a place in store order, so Listings 3 doesn't order the lines they
   first name.
5. `txtar` `atDuplicateReadingsAgree`: `go/@a/instructions` given twice
   is a `duplicate-entry`, whose Left out is "The memo", and a pair with
   `@` entries, of which "only the `@` entries of the pair are left
   out". One reading leaves out the memo `go`, the other keeps it.
6. `versions` `versionProblemReadingsAgree`: a store with a newer minor
   memo version gets a `version` problem that versions.md 2 says leaves
   out nothing and the store model's row says leaves out the store.
7. `paths` `globAboveHomeSeesHome`: not a spec claim. `path=/**` and
   `path=/home/**` match no path under the home directory, because
   Notifications 5 rewrites those to `~` first. Types says so only for
   values under the home directory.
8. `order` `shapeBroaderFirst`: Requirements 4 says broader scopes come
   before the narrower ones within them (Order 3 to 5). A scope
   narrower than two scopes that aren't narrower than each other gets
   the earlier as its parent (Order 4), so pre-order can put it before
   the later one's blocks, with no pragmas at all: `language=go`, then
   `activity=coding language=go`, then `activity=coding`. `order4`
   `shapeBroaderFirst4` is the same over four blocks.
9. `problems` `stateTwiceReadingsAgree` and `promiseStateB`: "When a
   property that doesn't repeat is given twice, every occurrence is left
   out" competes with the `pragmas` row ("The memo").
   Read the first way, `state=disabled` given twice is dropped and the
   memo is printed, against "it never adds one".
10. `problems` `promiseName`: a store `name` given twice is left out, so
    the store is unnamed and no longer a `duplicate-store` of an
    earlier one with that name, which adds the later store's memos.
11. `reports` `printingIsInjective`: a line feed in DETAIL prints as
    `\n`, and a literal backslash isn't escaped, so a detail with a line
    feed and one with a literal `\n` print the same line. "Identical
    report lines are printed once" then drops one of the two problems.
12. `reports` `reportLinesAreRecognised`: a `list` answer has no scope
    line and no empty line after its report lines, so a listing line for
    the attribute name `MALFORMED:` reads as a report line.
13. `listing_lines` `firstSeparatorEndsText`: the value `a #` is listed
    as `a\ #`, and with a comment the line is `a\ # # x`. "A comment
    starts with exactly ` # `" doesn't say the separator's space is
    unescaped, so a reader taking the first ` # ` cuts the text short.
14. `listing_lines` `bracketMeansTags`: a definition that starts with a
    bracketed word, on a line without tags (`topic # [draft] notes`),
    reads as tags and a definition.

The rest of the commands hold. Each of the models was also run against
planted false assertions or mutated rules, which Alloy caught, so the
checks that hold aren't vacuous.

## Not modelled yet

1. output Order over five blocks or more: one check ran into a
   15-minute timeout.
2. output Listings 5 and 6: where definitions come from, and the
   continuation lines.
3. store-model Definitions and Absent memos.
4. txtar here-documents beyond the WORD line and the marker-line escape.
5. Globs mixed into an element (`a*b/c`), and `?` against multi-byte
   UTF-8 characters.
