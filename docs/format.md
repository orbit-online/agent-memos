# Store file format

A `.memo` file is a UTF-8 txtar archive. Each line of the form
`-- NAME --` starts an entry. It ends at the next marker or the end
of the file. Text before the first marker is a file comment. Use LF
or CRLF. A missing final newline is implicit.

```text
-- store/properties --
version=1.0
name=example/migrations
-- store/docs --
topic=migrations # Changes to a database schema or its data
activity=reviewing # Examining a proposed change for problems
-- review-rollback/pragmas --
filter=topic=migrations activity=reviewing
-- review-rollback/instructions --
Identify any data the rollback would fail to restore.
```

Entries starting with `store/` describe the store. A memo groups
entries by slug, here `review-rollback`. Keep them together. Each
entry name must be unique. For a duplicate, the last entry takes
effect. See the [txtar specification](../spec/encodings/txtar.md)
for the full grammar.

## Keys and text

In key-value sections write `KEY=VALUE` without padding. The first
`=` separates the two. A line starting with `#` is a comment.
Blank lines are ignored. A trailing `# note` becomes part of the
value. Use `\#` to start a key with a literal `#`. A leading `\`
on a key is removed once. For a nonrepeating key, the last occurrence
wins and the duplicate is reported.

Instructions and program bodies are free-form text. They keep `#`
lines and drop surrounding blank lines. To include a literal marker
line, prefix it with `\`, as in `\-- store/docs --`. If the text
already has backslashes directly before such a marker, add one more.

For `description`, `rationale`, `provenance` and extension keys starting
with `@`, use `<<WORD` for multiline text. End with the same word alone
on a line. Marker lines need the same escape as in free-form text.
No other escapes or substitutions apply inside the text.

```text
-- review-rollback/annotations --
rationale=<<END
Adding the column back restores the schema.
It can't recover the old nicknames.
END
```

## `store/properties`

Every store needs this entry. Write `version=1.0` and `name=` followed
by a unique, nonempty, single-line name. Optional `description` says
what the store contains. Each key occurs once at most.

```text
-- store/properties --
version=1.0
name=example/migrations
description=Database migration reviews
```

The name identifies the store in imports even if you move the file.
Loading another store of the same name replaces this one and causes
a report.

## `store/imports`

An import gives a local alias to another store by its internal name.
Select both files in the config. An import neither locates a file
nor adds it to the call.

For example, to put the [personal summary](rules.md#add-a-personal-memo)
after the rollback check, add this entry to the personal store.

```text
-- store/imports --
import=example/migrations
```

Then put `after=migrations/review-rollback` in
`migration-summary/pragmas`. The last `/` separates alias from slug.

- Repeat `import=NAME` for different stores. The alias is the final
  path element up to its first dot. `example/migrations.v2` gives
  `migrations`. A derived alias can't be empty or start with `@`.
- To choose the alias, use `team=example/migrations` instead and refer
  to `team/review-rollback`. Keep aliases unique. A collision uses
  the last import and raises a report.

## `store/types`

Declare one `NAME=TYPE` per name, for example `project=string`.
The default for an unclaimed name is `string`. A store must declare
every name it supplies through static values or a program.

Declaring a name also takes over its automatic values from earlier
stores, even if this store supplies none. To describe a new value for
an existing name, use `store/docs` alone. See [types](filters.md#types).

## `store/docs`

Document a name or value on one line. Separate the subject and the
description with whitespace, `#` and whitespace. The subject ends at
the first unescaped space or tab. A missing description is empty.

```text
-- store/docs --
project          # The application the work concerns
project=roster   # The membership directory
topic=release\ notes # Changes described for users of a release
```

Write values in [filter notation](filters.md#escaping). A set
documents each member. A glob documents the pattern itself. A line
starting with `#` is a comment. Use `\#` for a name starting with `#`.
Documentation alone doesn't put a term in `memo list`. A listed filter
has to mention it.

## `store/values/static`

Write one raw `NAME=VALUE` per line. Repeat a name to supply several
values. Declare its type in the same store. Spaces in values are
literal. A relative `path` starts at the store's directory.

```text
-- store/types --
project=string
-- store/values/static --
project=roster
```

A static fact can select a memo without appearing in its scope.
Passing a project explicitly replaces all automatic project values.

## `store/values/dynamic` and `store/bin/NAME`

A dynamic entry selects a command for the platform. Each `store/bin/NAME`
entry supplies a program as free-form text with a final newline.
A store can also invoke installed programs. Review both before loading
another person's file. See [injectors](injectors.md) for argument
escaping, platform selection and the input and output rules.

## Memo entries

Use `SLUG/pragmas`, `SLUG/annotations` and `SLUG/instructions` with
the same slug. Choose a unique slug within the store. It can't be
empty, `.`, `..` or `store`, contain `/` or line endings, start with `@`
or have surrounding whitespace. Entry name elements and keys starting
with `@` are reserved for extensions.

| Section | Contents |
| --- | --- |
| `pragmas` | Repeat `filter` for alternative [filters](filters.md). Repeat `before` or `after` to order memos. Optional `state` is `enabled` by default or `disabled`. |
| `annotations` | Repeat `rationale` for reasons and `provenance` for sources. These stay out of answers. |
| `instructions` | Free-form text to return when a filter matches. |

A memo with no filter never matches. Disabled memos and those with
missing or blank instructions contribute neither answers nor listing
terms. They still occupy their slugs and get checked.

## Memo order

Stores follow config or `--store` order. Within a file the
`instructions` entries set memo order. Memos lacking that entry come
last, in order of first entry. Moving only a `pragmas` entry doesn't
move the corresponding instructions.

Answers group related scopes, so file order alone doesn't guarantee
reading order. Use `before=SLUG` or `after=SLUG` in the memo's
pragmas when order matters. Across stores use an
[import alias](#storeimports) and `ALIAS/SLUG`. An ordering reference
doesn't load the target. A missing target leaves the reference with
no effect. Ordering can pass through an intermediate memo even if
its filter doesn't match this call. Avoid cycles.

With the [two original rules](rules.md#check-what-changed), run
`memo get -- 'topic=migrations activity=reviewing'`. The summary
comes first because it has the broader scope. To put the rollback
check first, add the import to `personal.memo` and replace its
pragmas entry as follows. Keep its properties and instructions.

```text
-- store/imports --
import=example/migrations
-- migration-summary/pragmas --
filter=topic=migrations
after=migrations/review-rollback
```

Repeat the same call. The rollback reminder now precedes the summary.
With just `topic=migrations`, only the summary matches, as before.
For the original files offline, get `doc=first-memo/give-the-reminder-a-filter`
and `doc=rules/add-a-personal-memo`. See [answer order](../spec/memo.md#order).

## Lint directives

Write a comment starting in column one with a directive and one or
more comma-separated warning names. For example,
`# lint-ignore-memo undocumented?` allows the warning to be absent.
Without `?` an unused suppression can itself trigger a warning.

| Directive | Where to put it | Applies to |
| --- | --- | --- |
| `lint-ignore` | Key-value section or `store/docs` | Next line in the entry that doesn't start with `#` |
| `lint-ignore-memo` | Memo's `pragmas` or `annotations` | That memo |
| `lint-ignore-file` | Before the first marker | Whole file |

Directives affect [lint](cli.md#memo-lint). They don't repair a
problem reported by [check](cli.md#memo-check).
