# Find a missing or unexpected instruction

The review missed the lost nicknames. Before changing the memo, look
at the agent's calls up to the point where it reviewed the migration.

| What happened? | Start here |
| --- | --- |
| The agent never asked, or asked too late | [Check when it looked](#the-agent-skipped-the-lookup) |
| The call returned a report | [Read the first lines](#the-answer-starts-with-a-report) |
| The answer started with `OK` but the rule was missing | [Reproduce the call](#the-rule-is-missing-after-ok) |
| A rule appeared in the wrong task | [Find the matching condition](#a-rule-appears-too-often) |
| The right instruction arrived in time | [Check how the agent used it](#the-agent-had-the-rule) |

If the tool itself won't start, see [Installation problems](install.md#installation-problems).

## The agent skipped the lookup

Look for `session.phase=start` and the listings in a fresh session.
If they're absent, [check tool access](start.md#check-tool-access),
then check which [startup instructions](start.md#start-each-session-with-memo)
the agent actually read.

If startup worked, look at the terms the agent saw. For a migration
review, try `memo list -- topic` and `memo list -- activity`, or use
the agent's `list` tool with each name. Could someone choose
`topic=migrations` and `activity=reviewing` from those descriptions?

A conversation can turn from explaining SQL to reviewing it. A lookup
made during the explanation can't anticipate that change. If the agent
has only asked about migrations, have it ask again with the activity
included. If the agent lost the earlier answer when the conversation
was shortened, check that it repeated its startup lookups.

## The answer starts with a report

Read the lines before the first `SCOPE:`. A call can return useful
instructions alongside a report. Even the CLI's exit status can be 0
when a rule is missing.

- **`MALFORMED:`** means part of the request was left out. Correct the
  call and repeat it. For example, change `activity==reviewing` to
  `activity=reviewing`.
- **`BROKEN:`** points to a problem outside the request. Follow the
  reported location. The same extra `=` in a store's filter needs a
  change to the file. Repeating the correct call won't fix that filter.

Look up the name after `BROKEN:`, `error:` or `warning:` in
[Problems and warnings](problems.md). For example,
[`pragmas`](problems.md#pragmas) explains when a broken line removes
one filter and when it removes the whole memo. Offline, give the MCP
`get` tool `doc=problems/pragmas` as its notification, or run
`memo get --store=embed:docs -- 'doc=problems/pragmas'`. Substitute
the name from your report.

### Repair a broken filter

Here's a failure you can reproduce without touching a working store.
In an empty directory save this as `broken.memo`.

```text
-- store/properties --
version=1.0
name=example/migrations
-- store/docs --
topic=migrations # Changes to a database schema or its data
activity=reviewing # Examining a proposed change for problems
-- review-rollback/pragmas --
filter=topic=migrations activity==reviewing
-- review-rollback/instructions --
Identify any data the rollback would fail to restore.
```

Save the [personal summary store](rules.md#add-a-personal-memo) as
`personal.memo` in the same directory. For the file offline, get
`doc=rules/add-a-personal-memo`. Run both commands there.

```sh
memo get --store=broken.memo --store=personal.memo -- 'topic=migrations activity=reviewing'
memo check --store=broken.memo --store=personal.memo
```

The lookup reports `BROKEN: pragmas` and still returns the summary
instruction. The check exits with 1. Both point to
`review-rollback/pragmas:8`. Replace the filter line in `broken.memo`.

```text
filter=topic=migrations activity=reviewing
```

Repeat both commands. The lookup should now start with `OK` and return
both instructions. The check should print nothing.

## The rule is missing after OK

`OK` means the call has nothing to report. A misspelling can be a
perfectly valid string. Try the agent's exact request first, through
the same tool and in the same environment. Then compare it with a call
you expect to match.

1. **Look at one call at a time.** Two separate lookups for
   `topic=migrations` and `activity=reviewing` won't satisfy a filter
   requiring both. Try `memo get -- 'topic=migrations activity=reviewing'`.
2. **Check the store selection.** In a shell, `memo --help` shows the
   default config path. Check for an explicit `--config` or `--store`.
   Relative paths in YAML start at the config directory. A glob that
   finds no files can give a clean, empty result. With MCP, use `show`
   on the expected store to see whether the server can find it.
3. **Check the memo itself.** Run `memo show excluded` against the
   config in question. Look in the file for `state=disabled`, blank
   instructions or a missing filter. Run `memo lint` for likely mistakes.
4. **Compare the facts supplied automatically.** Use `memo show injected`
   in the original working directory or the MCP `injected` tool in the
   agent's session. A terminal and a server can have different facts.
   For instance, `embed:base` supplies the working directory as `path`
   on the CLI and leaves it out over MCP.

If `--store` makes a missing rule appear, compare the isolated call
with [how the configured stores combine](matching.md#how-stores-combine).
The isolated call skips the config's exclusions and can also lose
types and injected values supplied by other stores.

## A rule appears too often

Read the `SCOPE:` above the instruction. If the rollback reminder
appears during every migration task, look for a filter that says only
`topic=migrations`. A second, more specific filter on the same memo
gives it another way to match. It leaves the broad filter in effect.

If a condition seems to be missing from the scope, check
[which facts the scope shows](matching.md#what-a-scope-tells-you).
If the text appears twice, search the loaded stores for a second copy.
Different stores can both contain a memo called `review-rollback`.

## The agent had the rule

Read the answer as the agent saw it. Does “check rollback” mean
checking that the SQL runs, or checking whether the data survives?
Ask for the observation you need. In the example, “Identify any data
the rollback would fail to restore” gives the reviewer a specific
question to answer.

Check for competing instructions, including old wording left in a
startup file. Once you've [revised the rule](rules.md#revise-an-existing-memo),
try the task in a new session. If the agent came to the right conclusion
but you can't see the lookup, delivery is still unconfirmed.
