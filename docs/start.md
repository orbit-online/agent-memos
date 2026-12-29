# Set up memo with your agent

An agent with access to `memo` can help you write a first rule. You
control the config. With your permission, the agent can save the rule
and edit its startup instructions. To try the rule in isolation first,
[write it by hand](first-memo.md).

## Check tool access

After [connecting your agent](install.md), start a new session. Ask the
agent to call the `memo` server's `list` tool with `name` set to `topic`.
For a shell-only agent, ask it to run `memo list -- topic`.

Look for the call and its answer. An answer starting with `OK` means
the agent reached `memo` and the call reported no problems. A `BROKEN:`
line means the call reached the server or command but the listing may
be incomplete. Resolve the reported problem before relying on the result.

If the agent can't make the call, check that the server is enabled in
this session or that the agent's own shell can run `memo --version`.
If it fails to start, see [Installation problems](install.md#installation-problems).
A successful call shows that the tool is available. You can check whether
the agent uses it on its own [in a fresh session](#verify-a-fresh-session).

## Ask for guided setup

With no config file yet, the MCP server asks the agent to offer help.
You can decline and come back later. If you haven't had an offer, or
already have a config, you can start the same procedure yourself.

For an MCP connection, ask the agent to do this.

> Call the memo server's get tool with the notification
> `doc=setup/setting-up-memo`. Walk me through the result one step at a time.

For a shell-only agent, ask it to run the command.

> Run `memo get -- 'doc=setup/setting-up-memo'` and guide me through setup
> one step at a time.

You can [read the procedure](setup.md) before you decide. If the lookup
returns just `OK`, check whether your configuration includes `embed:docs`.
If you have the command, you can read the procedure offline even
when the config leaves out the documentation.

```sh
memo get --store=embed:docs -- 'doc=setup/setting-up-memo'
```

Give the agent the procedure directly. Use that override only for
reading documentation. Drop it when checking your actual setup.

Pick something you've had to remind the agent about more than once.
For example, a rollback that recreates a dropped column can still lose
all its values. During migration reviews you might want the agent to
identify any data the rollback would fail to restore.

## Choose which stores to load

Review someone else's store before enabling it. You're accepting
instructions for your agent, and lookups and ordinary checks can execute
programs in the store.

The agent can create a store through MCP or save an agreed file if it
has write access. You make any changes to the `memo` config yourself.

- **No config yet.** The agent can show you the complete file and where
  to save it. Review it and create the file yourself.
- **Existing config.** Add the proposed store entry to `stores`. If a
  pattern such as `*.memo` already picks up the new file, there's no
  entry to add.
- **Home Manager.** Add the path to
  [`programs.agent-memos.settings.stores`](install.md#home-manager) if
  needed and apply the change. Leave the generated file alone.

If your team already supplies the rule, you can go straight to
[checking it](#check-the-rule). Otherwise, review the proposed instruction
and the filter together before the agent saves them.

## Check the rule

Try two lookups through the interface your agent uses. For the
[migration example](first-memo.md), give the MCP `get` tool each
notification below in turn.

| Notification | Expected result |
| --- | --- |
| `topic=migrations` | No rollback reminder |
| `topic=migrations activity=reviewing` | Identify any data the rollback would fail to restore. |

In a shell, use your normal config for both calls.

```sh
memo get -- 'topic=migrations'
memo get -- 'topic=migrations activity=reviewing'
```

Other rules might apply to both tasks. For your own memo, pick a case
that should match, then leave out one fact the rule requires. If the
reminder never appears, check the reports at the top of the answer and
whether the agent loads the same store you edited.

## Start each session with memo

If your agent already starts with a `session.phase=start` lookup, skip
to [verification](#verify-a-fresh-session). Otherwise, request the startup
text through the interface the agent will use.

- With MCP, ask the agent to call `get` with `session.phase=init` as the
  notification and show you the result.
- With a shell, run `memo get -- 'session.phase=init'`.

Review the instructions in the answer. If you see `BROKEN:` or
`MALFORMED:`, resolve the report and ask again. If you get only `OK`,
check that your config still includes the built-in stores, particularly
`embed:usage` and `embed:facets`.

If you want the agent to start this way, give it explicit permission
to add the text to the file it reads at startup, such as `AGENTS.md`
or `CLAUDE.md`. You can also paste it there yourself.
Keep your existing instructions. Leave out `OK`, report lines and
`SCOPE:` headings. The text you keep tells the agent to look up
`session.phase=start` and discover the terms available for its work.

If you use Claude Code and have rules specifically for subagents,
check whether you need the [subagent hook](install.md#claude-code-subagents).

## Verify a fresh session

Open a new session that reads the instruction file you changed. Look
for the initial `session.phase=start` lookup and the listings. Then give
the agent a task without mentioning `memo`.

For the migration example, ask it to review this proposed change.

```sql
-- Apply
ALTER TABLE users DROP COLUMN nickname;
-- Roll back
ALTER TABLE users ADD COLUMN nickname TEXT;
```

Look for a call containing both `topic=migrations` and
`activity=reviewing` before the review. An agent can spot the lost
nicknames on its own. Seeing the reminder in the answer to that lookup
tells you it reached the agent in time.

| What you saw | Where to look next |
| --- | --- |
| No startup lookup | Check which instruction file this session reads and whether it has [tool access](#check-tool-access). |
| Startup worked, but no review lookup | Check whether the listings describe the topic and activity in terms the agent can recognise. |
| A lookup without the reminder | Repeat the exact call, including any spelling errors. Compare it with the [pair that worked](#check-the-rule). |
| The reminder arrived before the review | Delivery worked. If the review still missed the data loss, examine how the agent applied the instruction. |

If you moved a rule from the instruction file, the old wording still
applies to every task. Once you see the memo arrive, review the old
passage and give the agent permission to remove it. Try both tasks
again in fresh sessions. The reminder should now reach only the review.

If you're still unsure where the rule went, [trace the lookup](troubleshooting.md).
Once it's working, try [adding a rule that survives a change of task](rules.md).
