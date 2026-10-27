# agent-memos

`memo` gives an AI agent the instructions for the work in front of it, and
only those. Instructions live in memos, each with filters that name the work
it is for; the agent names its work, and `memo` prints the memos that match.
One static binary, plain text files, no service.

The [docs](docs/index.md) cover installing, the config, the command line, MCP
and writing stores. The [specification](spec/memo.md) defines every rule.

## Setting it up

Install `memo` ([Installing](docs/install.md)), then let your agent take you
through the rest. Paste this into a session:

```
Help me set up memo. Run `memo get -- 'doc=setup/setting-up-memo'` and
follow what it prints, one step at a time.
```

With memo connected over MCP instead, ask the agent to call memo's `get` tool
with `doc=setup/setting-up-memo`.
