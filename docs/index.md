# agent-memos

agent-memos lets you give an agent instructions that apply to particular
tasks. The agent describes its work to a tool called `memo` and gets the
instructions that fit.

A database migration drops the `nickname` column. The rollback adds it back.
The code passes review. Then someone asks, “Where do the old nicknames
come from?”

If you often have to raise this in reviews, you can ask your agent to
look for data loss whenever it reviews a migration. With agent-memos,
you write the instruction once and give it a condition called a **filter**.
Together they make a **memo**.

| What the agent tells `memo` | What this rule adds to the answer |
| --- | --- |
| `topic=migrations` | Nothing yet. The agent might just be explaining the schema. |
| `topic=migrations activity=reviewing` | Identify any data the rollback would fail to restore. |

The agent can ask again as it learns more, even halfway through a
conversation. A short entry in the agent's instruction file gets it
started. You keep the memos in plain text files called **stores**.

This works well for advice you can tie to facts the agent knows **before**
it acts. If every task needs a rule, you can leave it in the instruction
file. If a release must pass a check, enforce it in the release process.
An agent can miss a lookup or overlook an instruction it received.

## Try it

- [Connect your agent](install.md#connect-your-agent) for help writing
  your first rule. Already connected? [Ask for guided setup](start.md).
- [Install the command](install.md#install-the-command) and
  [write your first memo by hand](first-memo.md) to try the migration
  review in a terminal without changing your config.
- [Verify an existing setup](start.md#verify-a-fresh-session) to find
  out whether the agent received an instruction in time.

If someone has given you a store, review it before you load it. Its
instructions can change what your agent does, and a store can include
programs that run on your machine during lookups and ordinary checks.

## After your first memo

- [Change a rule](rules.md) when you keep making the same correction.
- [Share the review rule](sharing.md) while keeping your preferences local.
- [Find a missing or unexpected instruction](troubleshooting.md) by
  tracing a call from the task to the answer.
- [Adapt memo to your projects](customise.md) to supply facts such as
  the name of the application you're working on.
- [See how memo chooses instructions](matching.md) if you want to
  predict what a lookup will return.

## Integrate memo

Get [feedback while editing](editors.md), [check a pull request](action.md)
or [call memo from your own client](client.md).

## Reference

- [Command line](cli.md) and [MCP tools](mcp.md) give the arguments,
  results and failure modes for each operation.
- [Configuration](config.md) and [built-in stores](stores.md) explain
  what loads and in which order.
- [Store file format](format.md), [filters and lookups](filters.md)
  and [injectors](injectors.md) cover the text you write and the
  programs a store can run.
- Find a report by name in [Problems and warnings](problems.md).

The [memo specification](../spec/memo.md) defines matching and answer
order. The [txtar specification](../spec/encodings/txtar.md) defines
the file encoding.

## Instructions for agents

Use [Consulting memo](consult.md) during a task. For a user who wants
help getting started, use [Setting up memo](setup.md). These are
procedures for the agent. To choose what goes in a startup file,
see [Start each session with memo](start.md#start-each-session-with-memo).

With `embed:docs` loaded, each heading is available offline. Pass
`doc=consult/consulting-memo` or `doc=setup/setting-up-memo` to
the MCP `get` tool as its `notification`. The equivalent shell commands
are shown below.

```sh
memo get -- 'doc=consult/consulting-memo'
memo get -- 'doc=setup/setting-up-memo'
```

Find other sections with `memo list -- doc` or the MCP `list` tool
with `{"name":"doc"}`.
