# Change a rule

You ask for a summary of a migration. The agent says it removes a
column, and you have to open the SQL to find out which one. You'd like
the summary to name the table and column every time.

The [rollback reminder](first-memo.md) already mentions migrations.
Should you add a sentence to it? Try the two tasks side by side.

| Task | Name the tables and columns | Look for data lost on rollback |
| --- | --- | --- |
| Summarise a migration | Yes | No |
| Review a migration | Yes | Yes |

Adding the sentence to the review memo would leave you with the same
problem next time you ask for a summary. Give the new instruction its
own filter.

If the agent already has the right rule and missed it,
[find out whether it arrived](troubleshooting.md) before adding another copy.

## Turn a correction into a memo

“Please name the column” fixes the current summary. If you also want
the change to carry over to future sessions, say so. For example, you
could ask the agent to propose a personal memo for all migration
summaries, including the ones in reviews.

Look at the tasks the proposed rule would reach. Would you still want
the reminder while working on a different application? If the answer
depends on the project, [include that fact in the filter](sharing.md#add-a-rule-for-one-project).
If this is just a request for today's review, you can leave it in the
conversation.

## Find the words the agent will use

Ask the agent to list the values of `topic` and `activity`, or look
them up yourself.

```sh
memo list -- topic
memo list -- activity
```

With the [first memo](first-memo.md) loaded, you'll find
`topic=migrations` and `activity=reviewing`. The table and column names
matter whenever the topic comes up. You can leave the activity out.

If you need a new term, describe it under `store/docs` in the store
that introduces it. The agent sees the description when choosing terms,
before it has seen the instruction. A description such as “Changes to a
database schema or its data” helps it recognise a migration even when
the request just says “review this ALTER TABLE”.

## Add a personal memo

If you're working with an agent, ask to see the proposed filter and
wording together. An agent with the MCP editing tools can inspect the
store with `show` and save the agreed rule with `write_memo`.

If you already have a personal store, append just the two
`migration-summary` sections after checking that the slug is free.
The part before the slash is the memo's **slug**. It identifies the
memo within that store.

Otherwise, save this as `personal.memo` beside your config and add
`- personal.memo` to the existing `stores` list. Skip the extra entry
if a glob already covers the file.

```text
-- store/properties --
version=1.0
name=example/personal
-- migration-summary/pragmas --
filter=topic=migrations
-- migration-summary/instructions --
Name the affected tables and columns in the summary.
```

## Check what changed

With both [personal.memo](#add-a-personal-memo) and the
[review memo](first-memo.md#give-the-reminder-a-filter) loaded,
compare the answers. For the files offline, get
`doc=rules/add-a-personal-memo` and `doc=first-memo/give-the-reminder-a-filter`.

```console
$ memo get -- 'topic=migrations'
OK

SCOPE: topic=migrations
Name the affected tables and columns in the summary.
```

```console
$ memo get -- 'topic=migrations activity=reviewing'
OK

SCOPE: topic=migrations
Name the affected tables and columns in the summary.

SCOPE: topic=migrations activity=reviewing
Identify any data the rollback would fail to restore.
```

Check one task outside the topic too. A call with just
`activity=reviewing` should return neither of these reminders.
Other stores may contribute their own instructions to any of the calls.

## Revise an existing memo

When the same tasks still need the rule, edit its `instructions`.
When it arrives at the wrong time, inspect its `filter` lines. Each
line is another way to get the whole memo. Changing the text affects
every one of those tasks.

Suppose you now want the rollback check when planning a migration too.
For this variation, replace the [original review memo's](first-memo.md#give-the-reminder-a-filter)
pragmas section with these lines.

```text
-- review-rollback/pragmas --
filter=topic=migrations activity=reviewing
filter=topic=migrations activity=planning
```

If `planning` is new, add `activity=planning # Deciding how to carry out a change`
to the existing `store/docs` section. Try each activity with
`topic=migrations`, then try the topic alone. Keep this change only if
the rule really applies to both activities.

For a decision someone might revisit, put the reason in an annotation.
For example, insert this section between the review memo's pragmas and
instructions.

```text
-- review-rollback/annotations --
rationale=Recreating a dropped column leaves its old values missing.
```

Use `provenance` in the same section for a source such as the review
where the team made the decision. Both stay in the store, out of the
agent's lookup answer.

## Retire a rule

To try working without a memo you maintain, add `state=disabled` to
its `pragmas` section. Remove that line to bring it back. A disabled
memo drops out of lookups and listings, but `memo check` still examines
it. If only you want to skip a team rule, [exclude it in your config](sharing.md#skip-one-shared-rule).

Before deleting a memo, search for its slug in `before` and `after`
lines and for its terms in other instructions. Once you've removed
the memo's sections and updated any references, run `memo check` and
`memo lint`, then repeat a lookup that used to return the memo. Try the
task in a fresh session if the agent has already read the old rule.
