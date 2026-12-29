# Problems and warnings

Use the name after `BROKEN:`, `error:` or `warning:` to find the
entry on this page. For example, the [broken migration filter](troubleshooting.md#repair-a-broken-filter)
gives this report.

```text
BROKEN: pragmas: example/migrations review-rollback/pragmas:8: filter: unknown operator == at byte 26
```

Read [`pragmas`](#pragmas) for the remedy. Here `example/migrations`
is the store name, `review-rollback/pragmas` is the entry and `8` is
the file line. Count bytes starting at 1 in the filter **after**
`filter=`. Byte 26 is the first `=` after `activity`.

| Where it appears | What to do |
| --- | --- |
| `MALFORMED:` in `get` | [Correct the call](#malformed-attributes) and repeat it. |
| `BROKEN:` in `get` or `list` | Keep any usable text. Some instructions or listing terms may be missing even with exit status 0. |
| `error:` from [`check`](cli.md#memo-check) | Repair the reported problem. For a trusted setup, run the check again with injectors enabled. |
| `warning:` from [`lint`](cli.md#memo-lint) | Review a likely mistake. A warning alone doesn't remove anything from a lookup. |

Repeat the original lookup after a repair. Some reports depend on the
particular request, transport or working directory. If no report
explains the result, [trace the missing instruction](troubleshooting.md).

## Malformed attributes

`MALFORMED: REASON: ATTRIBUTE` means `get` left out an explicit
attribute and used the rest. The same malformed spelling is reported
once. Even a rejected `NAME=` attribute can suppress injected values
for that name. Send the **whole** corrected notification again.

| Reason | Remedy |
| --- | --- |
| `syntax` | Supply one concrete value per attribute. Change `activity==reviewing` to `activity=reviewing`. [Escape spaces](filters.md#escaping) inside a value. |
| `type TYPE` | Check the type with `memo list -- NAME`. For `full-date` use a date such as `2026-10-15`, without a time. |
| `transport` | Use bytes the interface can carry. MCP requires valid UTF-8. |

An invalid automatic value gives [`injected`](#injected). A malformed
filter in a file gives [`pragmas`](#pragmas).

## Loading stores

Start with the config and file paths if several unrelated rules
disappeared together. A problem in one store can also leave imports
in other stores unresolved.

### `config`

`memo` couldn't read or interpret the selected config. Check the
`--config` path, permissions, YAML structure and glob syntax. A config
error leaves the call without its configured stores.

`memo --help` shows the default path. A missing **default** file
selects the built-ins. An explicit path must exist. Compare the file
with a [working config](config.md#keys).

### `read`

A selected store couldn't be read. Check the reported path, file
permissions or spelling of the `embed:` identifier. Other readable
stores can still contribute.

Resolve relative config entries from the config directory and
`--store` paths from the working directory. A valid config glob with
no matches gives no `read` report.

### `utf-8`

<!-- generated: problem -->

Reopen the original file in the encoding it was saved with, then
save the whole file as UTF-8. Check embedded program text too.
The entire store stays out of the call until it decodes.

### `version`

<!-- generated: problem -->

Look for an exact `-- store/properties --` marker followed by
`version=1.0`. If the marker looks right on line 1, check for a
[byte order mark](#bom). For a store written to a newer specification,
check compatibility before changing the declared version.

### `store`

<!-- generated: problem -->

Check `store/properties` for a nonempty single-line `name` such as
`name=example/migrations`. A missing or broken name costs the whole
store. For an unknown key, check the spelling and whether it belongs
in a [different section](format.md).

### `duplicate-store`

<!-- generated: problem -->

Compare the internal `name` values. Only the later store survives.
Check for a file selected both explicitly and by a glob, or an editable
copy loaded alongside its built-in original. Remove the extra entry.
If the stores are independent, give each a unique name and update
imports.

### `import`

<!-- generated: problem -->

Compare the name on the right of `=` in `store/imports` with the
target's `name` in `store/properties`. Load the target in the same
call and resolve any errors that prevented it loading.

For example, `import=example/personal` needs a loaded store named
`example/personal`. Its filename can be `personal.memo`. An import
alone doesn't open that file. See [imports](format.md#storeimports).

## Entries and ordering

Use the entry name and line in the report to find the affected part
of the [store file](format.md). Fix structural errors before deciding
whether the remaining filters describe the right task.

### `entry`

<!-- generated: problem -->

Check the marker for a misspelled section, extra slash or invalid slug.
For example, change `-- review-rollback/instruction --` to
`-- review-rollback/instructions --`. If the line belongs in the
instruction text, escape it as `\-- review-rollback/instruction --`.

### `duplicate-entry`

<!-- generated: problem -->

Find both markers with the same entry name. The last supplies the
content. Merge the lines you want into a single entry. To give a memo
two filters, put both `filter=` lines under one `SLUG/pragmas` marker.

### `duplicate-property`

<!-- generated: problem -->

Keep one occurrence of the reported key, alias or documented subject.
The last occurrence wins. For imports, check the aliases derived from
store names. For documentation, check whether a set already includes
the separately documented value.

### `property`

<!-- generated: problem -->

Check the named entry for a missing `=`, an invalid name or an
unfinished multiline value. In `store/docs` check the subject and the
space before `#`. In `store/values/dynamic` check the platform key and
supply a command. Repair the affected line, then run `memo check`.

### `pragmas`

<!-- generated: problem -->

For a filter, check the indicated operator, escapes and type. Change
`filter=topic=migrations activity==reviewing` to
`filter=topic=migrations activity=reviewing`. Other valid filters on
the memo can still match.

A broken ordering reference, unknown pragma or invalid `state` can
remove the entire memo. Use `enabled` or `disabled` for `state` and
a slug or `ALIAS/SLUG` for `before` and `after`.

### `cycle`

<!-- generated: problem -->

Trace `before` and `after` through the named memos. The report lists
them in store order. Follow their references to find the loop.
Remove or reverse the constraint that closes it. All the memos can
still appear, but the cycle can't enforce their relative order.

For a memo that refers to itself see [`circular-reference`](#circular-reference).

## Types and automatic values

A later store can change how a filter in an earlier file is read.
Compare [store order](config.md#stores) and the values seen by the
actual caller before changing the filter.

### `unknown-type`

<!-- generated: problem -->

Check the spelling in `store/types` against the [supported types](filters.md#types).
For example, use `boolean` for `true` and `false`. If the last store
typing the name gives it an unknown type, filters using that name,
its attributes and its documentation drop out together.

### `untyped`

<!-- generated: problem -->

Declare the emitted name in `store/types` in the **same store** as
the static value or injector. For `project=roster` add `project=string`.
A declaration in another file doesn't qualify. Check for a typo
before adding a second name.

### `retyped`

<!-- generated: problem -->

Compare `store/types` in the two reported stores. The later type
applies across the call and can invalidate earlier filters. Agree on
one type or give the different concepts separate names. If a store
only adds descriptions, remove its redundant type declaration.

### `redocumented`

<!-- generated: problem -->

Two stores describe the same name or value differently. Compare the
full `store/docs` lines, including trailing spaces in the descriptions.
The later text wins. Keep a single definition or make the descriptions
identical.

### `injected`

A static or program-supplied value doesn't fit its type. Fix the
source of the value. For example, a `full-date` needs `2026-10-15`
in place of `tomorrow`. Other valid values can still be used.

Even a value overridden later in the call gets checked. Compare
`memo check --no-injectors` with `memo check` on trusted stores to
distinguish a static value from program output.

### `home`

A `path` value starting with `~` couldn't expand because the process
has no usable home directory. Check the environment of the actual
caller or replace the leading `~` with an absolute path.

An affected filter can't match. For an MCP lookup, check where the
server runs. Changing the environment in a separate terminal won't
change a running server.

### `relative-path`

A relative `path` in a filter or static value has no usable store
directory or climbs above the root. Resolve it from the store file's
directory and remove excess `..` components, or use an absolute path.

Embedded stores have no directory. In explicit calls and injector
output, [supply absolute paths](filters.md#paths) from the start.

## Programs and transport

If the same store behaves differently from a shell and an agent,
compare `memo show injected` with the MCP `injected` tool. Both run
store programs. Inspect unfamiliar programs first.

### `injector`

<!-- generated: problem -->

Read the detail before changing the filter. If the command couldn't
start, check its name, interpreter and permissions. If an extracted
program can't execute, check whether the [temporary directory](injectors.md#programs-and-environment)
allows execution.

| Detail | What survives | What to change |
| --- | --- | --- |
| Nonzero exit, timeout, failed launch or output overflow | No values from that run | Fix the command or reduce its [runtime and output](injectors.md#limits-and-background-processes). |
| Invalid stdout line | Other valid lines from a successful run | Print one raw `NAME=VALUE` per line. Remove progress messages. |
| Free text on stderr | Valid stdout on success | Remove routine logging or use a [named problem](#injector-stderr). |

### `refused`

<!-- generated: problem -->

The implementation declined to run the injector. Check the caller's
execution restrictions with the user. If the fact is known, supply
it explicitly for the lookup. A static check with `--no-injectors`
skips programs deliberately and doesn't itself report a refusal.

### Injector stderr

An injector can choose its own problem name. If a `BROKEN:` name isn't
listed here, inspect the named store's program and the attribute in
the detail. The program can still have supplied valid values.

For example, `project=stale project.txt needs an update` on stderr
reports `stale` for `project`. The format is `NAME=PROBLEM` followed
optionally by a space and a detail. Other stderr text becomes an
[`injector`](#injector) problem even on a successful exit.

### `mcp-meta`

The call's metadata exceeded 32,752 bytes as encoded JSON. Injectors
still ran without `MEMO_MCP_META`. Reduce the metadata sent by the
client and repeat the call. Check `injected` for facts that depended
on it.

If the variable contains only client information and there's no size
report, check [which protocol version the call declares](mcp.md#request-metadata).

### `transport`

MCP couldn't send part of an answer as UTF-8. Look for an invalid
byte in a resolved path, the instruction text or a listing. Fix the
source of those bytes. The CLI can show bytes MCP can't carry.

An invalid scope or instruction drops the whole block. An invalid
name or value drops its listing line. If only the documentation is
affected, the rest of the line survives. For an unreadable store
file see [`utf-8`](#utf-8).

### `overlap-limit`

The search for a value satisfying a filter hit its work limit.
Simplify combinations of globs, especially multiple exclusions on
the same name. Try `get` with concrete values to check a particular
case.

- In `list` a `BROKEN: overlap-limit:` report means the filter
  contributed no terms to that listing.
- In `lint` the warning means the search couldn't establish whether
  the filter can ever match. A proven contradiction gives
  [`unsatisfiable`](#unsatisfiable) instead.

## Lint warnings

Run `memo lint` with the stores you intend to use together. A warning
can appear in isolation because another file supplies a type, a
description or an ordering target. Fix `memo check` errors first.
The [`overlap-limit`](#overlap-limit) warning can also appear in
a listing.

### `no-filter`

The memo has no usable filter and can never match. Check for an
earlier `pragmas` error or a slug mismatch between entries. Add a
filter describing when to deliver the instructions.

For the rollback reminder use
`filter=topic=migrations activity=reviewing` in
`review-rollback/pragmas`.

### `empty`

An enabled memo has missing or blank instructions. Check the slug
and the spelling of `SLUG/instructions`. Supply the text, remove the
unused entries or mark a draft `state=disabled` in its pragmas.

### `unsatisfiable`

No possible call satisfies this filter. Check for conflicting bounds,
empty sets or two constraints that require different values of the
same name. A single value must satisfy all constraints on that name.

For example, replace `activity=planning activity=reviewing` with
`activity={planning,reviewing}` if either activity should match.

### `unknown-lookup`

A lookup in the instruction text uses a name that no loaded filter
constrains. Check the name in the lookup and whether the store that
uses it is loaded. A type declaration alone won't clear this warning.

For example, a lookup for `activities` won't find terms for `activity`.
This warning checks names. It can't tell you whether the supplied
values will select the intended rule.

### `dangling-reference`

A `before` or `after` target can't be found. Check the slug, import
alias and loaded stores. A disabled memo or one with blank instructions
can't serve as an ordering target.

If the target was renamed, update the reference. If it was removed,
delete the obsolete pragma. See [memo order](format.md#memo-order).

### `circular-reference`

A memo orders itself before or after itself. Remove that pragma or
point it at the intended other slug. For a loop through several
memos see [`cycle`](#cycle).

### `undocumented`

A filter uses an attribute name that no loaded store describes.
Add a line for the name in `store/docs`. Describing one of its values
alone leaves the name undocumented.

For example, `project # The application the work concerns` explains
the name. `project=roster # The membership directory` explains one
value. The warning appears once per name.

### `empty-documentation`

A `store/docs` line has a subject but no description. Add ` # ` and
a short explanation after the subject, or remove the line. An empty
description can replace useful text from an earlier store.

### `unclaimed-documentation`

Neither this store nor any earlier one declares a type for the
documented name. Load the defining store first. If this is a new
name, declare it in `store/types` where it belongs.

For example, load `embed:facets` with its [usual dependencies](config.md#keys)
before documenting `topic=migrations`. Declaring `topic=string` again
can replace earlier automatic values.

### `unfit-documentation`

A documented value wouldn't work in an equality filter for this
name. Check the final type and every member of a set. Use concrete
values for types other than `string` and `path`, the only types
that support globs.

### `unused-documentation`

No loaded filter mentions the documented name or value, and this
store doesn't type the name. Check for a spelling change or a
missing store before deleting the description.

A glob and the literal values it matches are different subjects.
Document the pattern if that's what the filter uses.

### `bad-version`

A release component in a value of type `version` doesn't begin with
a digit. Check filters, documented values and static values for a
prefix like `v` or an empty component. Use the same version spelling
as the caller.

This warning concerns attribute values such as `model.version`.
For the store format version see [`version`](#version).

### `version-mismatch`

This store declares an older format version than a store it imports.
Compare the two `store/properties` sections. Check which versions
your executable supports before updating either store.

### `unused-injector`

The `unix` and `windows` commands already cover every platform, so
`default` can never run. Remove the unused command or choose which
platform should fall back to it. A failed command doesn't trigger
a fallback.

### `blank-line`

A key-value section contains a blank line. Remove it or use a line
starting with `#` to separate groups. A blank immediately before the
next marker belongs to the preceding section.

### `scattered-memo`

Entries for one slug are separated by other entries. Move that
memo's pragmas and annotations next to its instructions. Keeping
the `instructions` entry in place preserves memo order.

### `bom`

The file starts with a UTF-8 byte order mark. Save it as UTF-8
without a BOM. An invisible prefix on the first marker can hide
`store/properties` and cause a `version` error too.

### `unused-ignore`

A lint directive is misplaced, names no known warning or suppresses
nothing. Check the spelling and [directive placement](format.md#lint-directives).
Remove stale suppressions. A lint directive can't suppress
`unused-ignore` itself.

`lint-ignore` targets the next line in the entry that doesn't start
with `#`, even if it's blank. If the warning depends on the loaded
stores and may legitimately be absent, append `?` to its name, as in
`# lint-ignore-memo undocumented?`. That still requires a valid name
and placement.
