# Formal models of the specs

[Alloy 6](https://alloytools.org/) models of the specs in `../spec/`.
Each model states the specs' claims as `check` and `run` commands. A
check that holds is a claim Alloy found no counterexample for within its
scope. A check with a counterexample is a claim the spec makes and
breaks.

The models follow the spec as it is, errors included. A check that
fails because of a known spec error has `expect 1` and a `// KNOWN:`
comment that says why.

## Running

```bash
models/check
```

`check` runs every model and prints `ok`, `known` or `FAIL` per
command. `known` is a check with `expect 1` that has its
counterexample. A known check that holds is a `FAIL`: the spec error
is gone and the `expect 1` is stale. For a failure `check` also prints
the spec text the command encodes and the instance. Instances with an
arithmetic overflow are left out (`alloy6 exec -n`). Without `alloy6`
and `jq` on `PATH`, it re-runs itself in
`nix shell nixpkgs#alloy6 nixpkgs#jq`.

```bash
models/check written_form
```

Runs one model.

```bash
models/check -v query_language
```

Prints the instance of every command, not only of the failures.

```bash
models/check --known
```

Lists the known spec errors: each `expect 1` check with its spec text
and `// KNOWN:` comment.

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
| `query_language.als` | Query language | Covers, Overlaps and a shortcut for it, Query requirements 5, 7 and 8, Notifications 3 |
| `written_form.als` | Query language, Output | Listing lines and the written form of lookups and calls, as bytes |
| `output.als` | Output | Scope 2 to 5: the narrower check, absorption, sameness |
| `listings.als` | Output | Listings 3 against Output requirements 3 |
| `txtar.als` | encodings/txtar.md | The marker-line escape; entry-name problems with `@` entries |
| `versions.als` | Versions | Versions 1 against the `version` problem |
| `store_model.als` | Store model, encodings/txtar.md | `duplicate-store`'s self-reference, deduced aliases and `store/imports` 2, memo references |
| `paths.als` | Query language | `~` expansion against path values, globs and `!=`; the `home` problem |
| `order.als` | Output | Order 1 to 3 over three blocks and all six orders, against Output requirements 3 and 4 and the exact order the procedure replaced |
| `order4.als` | Output | `order.als`'s checks over four blocks and all 24 orders |
| `problems.als` | Store model, encodings/txtar.md | Store problems' left-out parts against "it never adds one", properties given twice |
| `reports.als` | Output | Report lines as printed; telling them from the rest of an answer |
| `listing_lines.als` | Output | Listings 4: splitting a listing line into text, tags and documentation |
| `key_value.als` | encodings/txtar.md | Key-value lines: the key escape, comments, marker lines; the `store/docs` split |
| `globs.als` | Query language | String and path globs against the examples in Types |
| `merging.als` | Store model, Output | Merging stores 1 to 6 and its ownership sentence, Documentation 1 and 3 to 5, Linting (unfit-documentation), Listings 5 |
| `value_order.als` | Query language | The order and equality of `number` and `version` as total preorders, and their examples |

`lines.als` holds the marker-line and escape rules the models share. It
has no commands.

## Instances for the implementation

`instances/` asks the models for instances the Go implementation then
answers, so the two are tested against each other. Each model there
opens one of the models above and records its answers in a sig `R`:

| Model | Opens | Answers | Go test |
|---|---|---|---|
| `query_language.als` | `query_language.als` | which filters cover and overlap which notifications | `ql` `TestAlloyInstances` |
| `output.als` | `output.als` | which scopes are narrower than which | `output` `TestAlloyNarrower` |
| `order.als` | `order.als` | the order Order 3 prints | `output` `TestAlloyOrder` |

```bash
models/instances/export [N] [MODEL...]
```

Runs the commands of each model for up to N solutions each (default
150) and writes `conformance/alloy/MODEL.json`, which the Go tests read.
Commit the regenerated files with the model change that caused them.

The first run found a model error: in `output.als`'s `holds`, `or` fell
inside `some k` without parentheses, so a clause whose only constraint
is its `=` set wasn't narrower than itself. `narrowerIsReflexive` now
checks it.

## Abstractions

A model is only as good as what it leaves out.

- **Values** are atoms. Two values are equal by their type exactly when
  they are the same atom.
- **Ordered types** share one total order over all values.
- **Globs** are atoms that match an arbitrary set of values. They are
  left out of ordered types, as Types says.
- **Notifications** are relations from attribute names to values.
  Matching is per attribute name, which is what single-valued
  notifications come to, since every constraint names one attribute
  name. `query_language.als` checks that against Matching and Overlaps
  as written (`coversIsMatching`, `overlapsIsOverlaps`).
- **Bytes** in `written_form.als` are classes: every byte in a class is
  treated alike by every grammar rule in the model. Tab goes with space,
  `<` and `>` with `=`, `?` with `*`, and `}`, `,`, `[`, `]` with `{`.
  `txtar.als` and `key_value.als` keep space (0x20) apart from other
  white space, since a marker line needs a space.
- **Clauses** in `output.als` have at most one `=` set constraint, so a
  clause's expansions (Scope 2) are its set's members.
- **Scopes** are small: three or four atoms per signature, sequences of
  up to four bytes. A check that holds says there is no counterexample
  that small.
- **Runs quantify only over the atoms an instance has.** A `run` whose
  predicate says "for all notifications" only covers the notification
  atoms in that instance, so the models state such claims as checks,
  or over values, which every instance has all of. A check whose claim
  says "some notification" has the same problem, so
  `query_language.als` closes its instances under single-valued
  notifications (`allSV`) for the checks that need it.

## Results

`models/check --known` lists the spec errors the models found. The
other checks hold. Each model was also run against planted false
assertions or mutated rules, which Alloy caught, so its checks can
fail.

The two readings of `redocumented` in `merging` disagree for the
documentation of attribute names exactly as for that of values
(`redocumentedReadingsAgree`, `redocumentedNameReadingsAgree`): a name
documented X, then Y, then Y. `redocumentedReadingsDifferAlike` checks
that for both, the every-earlier reading only adds pairs of stores with
a store between them that documents the same name or value.

Some checks hold by construction: the model's encoding already says
what they claim. They record the claim, but they can only fail if the
encoding changes.

1. `query_language` `twoEquals`: values are atoms, so equal by their
   type means the same atom. `union`: with filters ORed, it swaps two
   existential quantifiers.
2. `output` `sameScopesMeanTheSame` follows from `narrowerIsSound`.
3. `order` `oneFinalOrder` and `order4` `oneFinalOrder4`: each of
   Order 3's choices is a total order on distinct blocks, since
   pre-order is total on distinct scopes. `orderIsTransitive`
   restates how `ord` encodes store model Pragmas 2.
4. `versions` `versionProblemReadingsAgree`: a missing version is
   one the implementation doesn't support, by propositional logic
   alone.
5. `store_model` `referenceReadsBack`: a slug has no `/`, so the last
   `/` is the one between alias and slug.
6. `paths` `formsAgree`: matching sees only the expanded path, so two
   forms of one path are one input.
7. `problems` `promise`: a property given twice takes its last
   occurrence and `duplicate-property` omits nothing, so both
   readings are the same store.
8. `txtar` `atNeverCostsMore`: `entry` omits only entries this spec
   doesn't define that aren't `@` entries, so a defined entry is never
   omitted.
9. `written_form` `listedNameFitsLookup`: `namechar` has no backtick,
   and the written form uses `name`, so every name fits.
10. `globs`: the spec's examples run against a reference matcher. They
   test the matcher, and are there for an implementation to reuse.
11. `merging` `lastClaimantDecides`, `oneTypeEach`,
   `noRetypedMeansOneType` and `brokenIsListed` restate how the model
   encodes Merging stores 2, 3 and 6 and Linting (unfit-documentation).
12. `value_order` `numberOrderIsTotalPreorder` and `numberExamples`: a
   `number` value is the Int of its hundredths, so its order is Int's.
13. `store_model` `importAliasUsable` restates `store/imports` 2.

## Not modelled yet

1. output Order over five blocks or more: one check ran into a
   15-minute timeout.
2. store-model Absent memos, and Documentation 2: line feeds are bytes
   the merging model doesn't have.
3. txtar here-documents beyond the WORD line and the marker-line escape.
4. Globs mixed into an element (`a*b/c`), and `?` against multi-byte
   UTF-8 characters.
5. `version` values as bytes: `value_order.als` starts from components
   and runs, so the split at the first `+`, `-` and `.` and into
   longest runs is taken as given.
