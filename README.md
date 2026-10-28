# agent-memos

`memo` gives an AI agent the instructions for the work in front of it, and
only those. Instructions live in memos, each with filters that name the work
it is for; the agent names its work, and `memo` prints the memos that match.
One static binary, plain text files, no service.

The [docs](docs/index.md) cover installing, the config, the command line, MCP
and writing stores. The [specification](spec/memo.md) defines every rule.

## Setting it up

1. Install `memo` and connect it to your agent app as an MCP server. For
   Claude Desktop on macOS and Windows, download
   [`memo.mcpb`](https://github.com/orbit-online/agent-memos/releases/latest/download/memo.mcpb)
   and drag it onto **Settings → Extensions**. [Installing](docs/install.md)
   has the details and the other ways.
2. In a new chat, ask:

   ```
   Help me set up memo, one step at a time.
   ```

   memo's MCP server tells the agent where its setup guide is, and the agent
   takes you through creating your first store and memo. You add one line to
   memo's config yourself: the agent never changes the config.

An agent with a shell and no MCP server reads the same guide with
`memo get -- 'doc=setup/setting-up-memo'`.
