# Filters and lookups

A **filter** describes when to deliver a memo. A **notification** gives
the concrete facts for one call. A **lookup** in an instruction tells
the reader what to ask for.

| Where | Example |
| --- | --- |
| In `review-rollback/pragmas` | `filter=topic=migrations activity=reviewing` |
| At a shell | `memo get -- 'topic=migrations activity=reviewing'` |
| In the MCP `get` arguments | `{"notification":"topic=migrations activity=reviewing"}` |

The space in the filter means both facts must hold. The caller can
supply them in either order. To try the rule with and without the
activity, see [the first memo](first-memo.md).

## Filters

Put each `filter=` on its own line in the memo's `pragmas` entry.
Spaces or tabs between constraints mean **and**. Separate filters on
the same memo mean **or**. A memo matching several filters appears once.
A memo without a filter never matches.

| Constraint | What satisfies it |
| --- | --- |
| `topic=migrations` | The given value |
| `topic!=migrations` | A value other than the given one |
| `activity={planning,reviewing}` | Either member |
| `activity!={planning,reviewing}` | A value matching neither member |
| `topic=migr*` | A value beginning with `migr` |
| `date>=2026-10-01 date<2027-01-01` | One date within both bounds |

Every constraint requires a value for its name, including `!=`.
With `activity=planning activity=reviewing` in the call,
`activity!=reviewing` matches through `planning`. But the filter
`activity=planning activity=reviewing` can never match. One value
must satisfy every constraint on the same name.

A set occupies the whole value. Separate members with commas, without
padding. Members can include globs where the type permits them.
`topic={}` matches nothing. `topic!={}` requires any topic.
`<`, `<=`, `>` and `>=` take a single value of an ordered type.

## Notifications

Pass `NAME=VALUE` attributes separated by spaces or tabs. Repeat a
name to supply several values. Duplicates count once. Use concrete
values only. For example, the caller can send
`activity=planning activity=reviewing` to match either activity.
`activity={planning,reviewing}` is filter syntax and is malformed
in a call.

Each call starts fresh. For each name supplied explicitly, the
caller's values replace all automatic ones. Even a malformed attribute
beginning with `NAME=` suppresses automatic values for that name.
Read `MALFORMED:` lines before relying on an answer. Fix the attribute
and resend all the facts together.

A bare `memo get` or MCP `{"notification":""}` uses injected facts
alone. An empty value such as `topic=` is malformed.

## Escaping

In filters and written notifications, a backslash makes the next byte
literal. Quotes have no special meaning to `memo`. Shell quoting and
JSON escaping apply separately.

| Intended value | Filter or notification | MCP `get` arguments |
| --- | --- | --- |
| `release notes` | `topic=release\ notes` | `{"notification":"topic=release\\ notes"}` |
| A literal `*` | `topic=\*` | `{"notification":"topic=\\*"}` |
| `=draft` | `topic=\=draft` | `{"notification":"topic=\\=draft"}` |

- In values, escape literal spaces, tabs, `\`, `,`, `{`, `}`, `[`,
  `]`, `*` and `?`. Escape a leading `!`, `=`, `<` or `>` so it
  doesn't extend the operator. Escape backticks in notifications and
  inside lookups. A line feed can't be escaped.
- Names have no escapes. They can't contain any of those characters,
  backticks or line feeds. Dots and hyphens are fine.
- In a shell use `memo get -- 'topic=release\ notes'`. Static values
  and injector output use raw text, `topic=release notes`. Injector
  [command arguments](injectors.md#command-arguments) have their own
  escaping rules.

## Types

The last loaded store declaring a name in `store/types` sets its type
for every store in the call. An undeclared name is a `string`.
All types allow `=` and `!=`. Only `string` and `path` allow globs.
Numbers, versions, dates and times also support ordering comparisons.

| Type | Example | Comparison |
| --- | --- | --- |
| `string` | `migrations` | Exact bytes, case sensitive |
| `path` | `~/roster` | Exact bytes after [path expansion](#paths) |
| `boolean` | `true` | Only `true` and `false` |
| `number` | `-1.25` | Exact decimal, so `0.10` equals `0.1`. No exponent, leading plus or extra leading zeros. |
| `version` | `2.10-rc.1` | Numeric runs compare by value. `2.10` follows `2.9` and equals `2.10.0`. A prerelease sorts before its release. Build metadata after `+` is ignored. |
| `full-date` | `2026-10-15` | Local calendar date |
| `partial-time` | `22:00:00` | Local time of day, optional fractional seconds |
| `date-time` | `2026-10-15T07:00:00Z` | Instant, equal to `2026-10-15T09:00:00+02:00` |

Use real dates and times, uppercase `T` and `Z` and an explicit offset
or `Z` for `date-time`. Seconds of `60` and the offset `-00:00` are
invalid. A time window crossing midnight takes two filters, for example
`filter=time>=22:00:00` and `filter=time<06:00:00` on separate lines.

See the [type definitions](../spec/memo.md#types) for exact comparison
rules, including versions with mixed digits and text.

## Paths

For type `path` use an absolute value in a call or injector output,
such as `/work/roster`, `~/roster` or on Windows `C:/work/roster`.
Use forward slashes in filters and notifications. Windows also treats
backslashes left after unescaping as separators.

A leading `~` element expands to the process user's home. In a file's
filter or static value a relative path starts in the **store file's
directory**. For example, `path=../roster/**` in `team/roster.memo`
selects `roster` beside `team` and everything under it. Embedded
stores have no such directory.

Avoid empty components, `.` and trailing slashes except at a root.
Only a relative path can start with one or more `..` components.
They can't occur later or climb above the root. Paths are compared
without resolving symlinks or folding case.

## Globs

A filter glob matches the whole value. In a `string`, `*` matches
zero or more bytes and `?` matches one byte. Either can match `/`.
In a `path`, neither crosses `/`. Leading dots behave like other
characters.

| Path filter | Matches |
| --- | --- |
| `path=~/roster/*` | Direct children only |
| `path=~/roster/**` | The directory itself and everything below it |
| `path=~/roster/**/sql` | `sql` directly under `roster` or at any depth below it |

Elsewhere `**` is two ordinary stars. Bracket classes aren't part of
filter syntax. [Config file globs](config.md#file-entries) use
different rules.

## Lookups in instructions

Write a lookup on one line with **one literal backtick on each end**.
The keywords are lowercase. The reader carries it out separately.
A `get` answer doesn't expand lookups inside returned instructions.

```text
`memo:list`
`memo:list:activity`
`memo:get:topic=migrations activity=reviewing`
```

- `memo:list` asks for names in filters that could still match given
  the automatic facts. Names already injected are left out.
- `memo:list:activity` asks for a single name and the values mentioned
  in those filters, including excluded values in `!=` constraints.
  A pattern needs a concrete matching value in a call.
- `memo:get:` takes a nonempty [notification](#notifications).
  Include all facts needed for this lookup. An unescaped backtick
  closes it.

The backticks delimit the lookup even in plain text. When reading
examples through `embed:docs`, add them back around each lookup you
copy. See [`memo list`](cli.md#memo-list) and [`memo get`](cli.md#memo-get)
for calling the same operations directly.
