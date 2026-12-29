# Write your first memo by hand

Suppose a migration drops the `nickname` column and the rollback adds it
back. The schema looks right again, but the old nicknames are gone.

Give your agent a reminder to look for that kind of loss during a review.
You'll try the reminder in a terminal first. All you need is the
[`memo` command](install.md#install-the-command) and an empty directory.
For the file itself, [give the reminder a filter](#give-the-reminder-a-filter)
or get `doc=first-memo/give-the-reminder-a-filter` offline.

## Give the reminder a filter

Save this as `migrations.memo` in an empty directory.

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

The two sections named `review-rollback` belong to one memo. Read the
space in its filter as “and”. Both facts have to be present in the same
lookup. The lines under `store/docs` help the agent choose the words for
those facts.

## Try the same migration twice

From the directory containing the [example file](#give-the-reminder-a-filter),
ask about migrations. The `--store` option loads just this file for
the call. For a copy of the example offline, use
`memo get --store=embed:docs -- 'doc=first-memo/give-the-reminder-a-filter'`.

```console
$ memo get --store=migrations.memo -- 'topic=migrations'
OK
```

That bare `OK` is a useful result. The lookup succeeded and no
instruction matched. Now say what you're doing with the migration.

```console
$ memo get --store=migrations.memo -- 'topic=migrations activity=reviewing'
OK

SCOPE: topic=migrations activity=reviewing
Identify any data the rollback would fail to restore.
```

The `SCOPE:` line tells the agent when the instruction applies. If the
second call also gives you just `OK`, compare the spelling in the call
with the filter. To see the terms the agent can discover, try
[`memo list`](cli.md#memo-list).

```console
$ memo list --store=migrations.memo -- activity
OK

activity
activity=reviewing # Examining a proposed change for problems
```

You can stop here. So far, only calls that name your file have used it.

## Keep the memo for future reviews

Use the [migration example](#give-the-reminder-a-filter). If you're
substituting someone else's file, review it first. A config glob can
pick it up immediately and a lookup can run its programs.

Run `memo --help` and find the default path beside `--config`. Put
`migrations.memo` next to that config file, creating the directory if
needed. Relative store paths start there.

If [Home Manager](install.md#home-manager) generates your config, add the
store there and apply the change. If you maintain the file yourself,
add `- migrations.memo` to its `stores` list unless a pattern such as
`*.memo` already includes it.

If you're starting from scratch, save the following as
`config.yaml`. The list replaces the defaults, so it includes the
built-in stores you'll use after setup.

```yaml
stores:
  - embed:base
  - embed:agent
  - embed:session
  - embed:facets
  - embed:usage
  - embed:memos
  - embed:conventions
  - embed:docs
  - migrations.memo
```

Run the lookups again, this time letting `memo` find the file through
your config.

```sh
memo get -- 'topic=migrations'
memo get -- 'topic=migrations activity=reviewing'
```

Other instructions may appear. Look for the rollback reminder only in
the second answer. If it's missing from both, check the path in
`config.yaml` before changing the filter that just worked.

You've shown that `memo` can find your rule. To see whether the agent
asks for it in time, [set up the startup lookup](start.md#start-each-session-with-memo)
and [try the review in a fresh session](start.md#verify-a-fresh-session).
