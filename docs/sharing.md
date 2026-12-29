# Share and maintain a team store

A teammate wants the rollback check you use in migration reviews.
They already have their own way of writing summaries. Share the
review memo and keep the summary preference in your personal store.

**Before loading another person's store**, read the instructions and
inspect `store/values/dynamic` and `store/bin/`. A store can run a
program from the file or a command installed on your machine, even
during `list` or `check`. Review changes to shared files before they
reach a location your config loads.

## Use a team store

Review the team's files **outside any directory your config loads**.
A glob can pick up a file as soon as you put it there. Read the
instructions and inspect `store/values/dynamic` and `store/bin/`.
Even `memo list` and ordinary `memo check` can run those programs.
For a static review use `memo check --no-injectors` and `memo lint`
with `--store` for each file.

If the team uses Git, you can use the same stores on several machines.
Keep a checkout on each and point each machine's config at its local
paths. `memo` reads files on disk. Review incoming changes before
updating a checkout that supplies live instructions.

For the migration example, put the [original migrations.memo](first-memo.md#give-the-reminder-a-filter)
in a directory called `team` beside `config.yaml`. Keep the
[summary rule](rules.md#add-a-personal-memo) in `personal.memo` beside
the config. If you're trying this on your own, those two examples are
all you need. Offline, get `doc=first-memo/give-the-reminder-a-filter`
and `doc=rules/add-a-personal-memo` for the two files.

In your existing `stores` list, replace the old `migrations.memo` path
with `team/migrations.memo`. Keep the built-in entries and your personal
store. The end of your list should look like this.

```yaml
  - team/migrations.memo
  - personal.memo
```

If you're creating a config, start with the
[example config](config.md#keys)
(`doc=config/keys` offline). Replace its last entry with the two above.
A new list replaces the defaults. Loading both copies of
`example/migrations` causes a `duplicate-store` report even if the
files have different paths.

Try `memo get -- 'topic=migrations activity=reviewing'`. You should see
both reminders. A teammate who loads only the shared file alongside the
built-in stores gets the rollback check alone.

## Add a rule for one project

Roster is a membership directory. Its profile query uses `nickname`,
the column the [migration drops](start.md#verify-a-fresh-session).
To try the example, create a directory called
`roster` and save this query in it as `profile.sql`.

```sql
SELECT COALESCE(nickname, full_name) AS display_name
FROM users;
```

The same team works on other applications. Asking about `profile.sql`
in every migration review would send people looking for a file they
don't have. Save the following as `team/roster.memo` beside the
[shared migration store](#use-a-team-store).

```text
-- store/properties --
version=1.0
name=example/roster
-- store/types --
project=string
-- store/docs --
project # The application the work concerns
project=roster # The membership directory
-- migration-profile/pragmas --
filter=topic=migrations project=roster
-- migration-profile/instructions --
Check profile.sql for references to changed columns.
```

Add `- team/roster.memo` to the same `stores` list unless a glob already
loads it. With the example stores and no automatic project value,
compare these calls.

```sh
memo list -- project
memo get -- 'topic=migrations activity=reviewing'
memo get -- 'topic=migrations activity=reviewing project=roster'
```

The listing gives you the new term. Only the last call adds the profile
check. Look at the query again. Even though it has a fallback for
a null nickname, it still refers to a column that will no longer exist.

A teammate loading both team files gets the rollback and profile
checks on that call. If you also load the personal summary rule,
it still applies to both reviews. For the other files, get
`doc=sharing/use-a-team-store` offline.

The standard startup listings don't include a new name like `project`.
For an agent that knows the project, add a
[project listing at startup](customise.md#teach-the-agent-a-new-name).
If the directory identifies it reliably, you can
[supply the project automatically](customise.md#detect-the-project-in-a-directory).

## Skip one shared rule

Suppose you've already covered the rollback check in your own process.
To skip just that memo, replace the `team/migrations.memo` item in
your config's `stores` list with this item. Leave the other entries
in place.

```yaml
  - store: team/migrations.memo
    exclude: [review-rollback]
```

The name in `exclude` is the slug from `review-rollback/pragmas`.
Excluding a memo leaves the rest of the store active, including any
programs it runs.
Run `memo show excluded` to see which file and slug the exclusion
actually caught. Repeat the migration review lookup. The other rules
should still appear. Restore the plain path entry before continuing
with the examples that use the rollback reminder.

If you're testing an exclusion, use the config. Passing `--store`
directly leaves the config's exclusions out of the call.

## Review a team change

Start with the patch. A new filter may bring an old instruction into
a different task. A renamed slug can leave a teammate's exclusion
matching nothing. A changed program may run on everyone's next lookup.
Review the patch outside any checkout your active config loads.

To check the [shared migration](#use-a-team-store) and
[Roster](#add-a-rule-for-one-project) stores without personal preferences, save
`team-check.yaml` next to the `team` directory. This is a separate
config for review. It includes the built-in stores that supply the
shared vocabulary and the two team files. For copies of the files
offline, get `doc=first-memo/give-the-reminder-a-filter` and
`doc=sharing/add-a-rule-for-one-project`.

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
  - team/migrations.memo
  - team/roster.memo
```

From the directory containing that config, you can examine a proposed
change without running its injector programs.

```sh
memo check --config=team-check.yaml --no-injectors
memo lint --config=team-check.yaml
```

`check` reports problems such as an invalid filter. `lint` flags likely
mistakes that can still load, such as a memo with no filter. Either
command exits with status 1 when it has findings.

Once you trust the programs, run the full check. Then change one fact
at a time in the lookup.

```sh
memo check --config=team-check.yaml
memo get --config=team-check.yaml -- 'topic=migrations'
memo get --config=team-check.yaml -- 'topic=migrations activity=reviewing'
memo get --config=team-check.yaml -- 'topic=migrations activity=reviewing project=roster'
```

With the original examples, the first lookup has neither team reminder,
the second has the rollback check and the third has both. Include the
two calls that best illustrate your change in the review so the next
maintainer can repeat them.

You can use the same `team-check.yaml` for
[editor diagnostics](editors.md#vs-code-and-vscodium) and
[pull-request checks](action.md#check-a-team-config-on-pull-requests).
