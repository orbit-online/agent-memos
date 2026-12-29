# <img src="assets/icon.png" width="40" height="40" align="absmiddle" alt=""> agent-memos

Conditional, composable, maintainable agent instructions.

Write a thousand instructions, and the agent reads the ten that apply. It
tells `memo` what it is working on and gets back the memos that fit. A memo
is a few lines, written once and loaded wherever it applies; everything else
stays out of the context. Stores of memos are plain text in git, with a
checker, a linter and a language server behind them.

The plugin connects the `memo` MCP server to the agent. Ask the agent to set
memo up with you to create your first store.

In Claude Code the plugin also runs `memo hook claude-code` before its MCP
`get` calls to mark subagent lookups. Bash support is opt-in. See
[the hook settings](https://github.com/orbit-online/agent-memos/blob/main/docs/cli.md#memo-hook-claude-code).

## What the plugin runs and fetches

The plugin carries a small launcher for each system in place of the memo
binary. On first use the launcher downloads the release archive for the
system from GitHub (github.com/orbit-online/agent-memos/releases), checks it
against the SHA-256 that the plugin pins, and keeps `memo` in the directory
that `CLAUDE_PLUGIN_DATA` names. memo itself makes no network calls and
needs no API keys.

License: MIT
