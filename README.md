# <img src="nix/docs/theme/mark.svg" width="40" height="40" align="absmiddle" alt=""> agent-memos

**Conditional, composable, maintainable agent instructions.**

Give your agent the right instructions at the right time.

As your `AGENTS.md` grows, so does the amount your agent has to read at
the start of every session. With agent-memos, each instruction describes
when it applies. You can have hundreds of them, and your agent only needs
to read the handful relevant to its current task.

You can write down how you like code reviewed, how you work with Go and
what's particular to each of your projects. When your agent reviews Go
code in one of those projects, the three come together.

An instruction can apply to a dozen projects and still need updating in
just one place.

The same principle extends to teams and organizations. Everyone maintains
their own instructions, and the agent brings them together.

[Get started](#get-started) · [Documentation](docs/index.md) · [Examples](#examples)

## Examples

You ask your agent to review a change to your Go checkout service.
It now retries a payment if the request times out.

The agent describes the task to `memo` and gets back three instructions
you wrote at different times.

| When | Your instruction |
| --- | --- |
| Reviewing code | If you find a bug, show me a test that reproduces it. |
| Working in Go | Use `httptest` to simulate HTTP servers in tests. |
| Working on checkout | Reuse the payment ID on retries. A new ID means a new charge. |

The agent comes back with a failing test. Its `httptest` server accepts
the payment but takes too long to reply. The client tries again with a
new payment ID. The test expects one charge and gets two.

You can put dates on instructions too. A rule about what to merge
during a code freeze can expire the day the freeze ends.

You can limit “Write scripts in PowerShell” to sessions running on
Windows. With [injectors](docs/injectors.md), you can add your own
conditions based on anything a script can tell you, such as
[which version of Git is installed](docs/filters.md#types).

## Get started

[Connect your agent](docs/install.md#connect-your-agent), start a new
session and [ask for help with setup](docs/start.md#ask-for-guided-setup).
Pick something you've had to tell your agent twice.

To try it in a terminal without changing your configuration,
[write your first memo by hand](docs/first-memo.md).

Memos live in plain text files called *stores*. You can keep them in Git,
[share a store](docs/sharing.md) and [check changes in GitHub Actions](docs/action.md).
The [language server](docs/editors.md) offers completions and points out
mistakes as you type.

## Measured performance

With a conventional `AGENTS.md`, you can measure how often agents follow
an instruction. With agent-memos, you can also measure how often they
retrieve it in time. This makes it possible to evaluate changes to the
wording and scope of individual instructions separately.

We audited 366 Claude Code sessions on one installation. After
exclusions, 3,988 checks remained. Agents followed the instruction in
76.8% of checks where we could confirm they'd looked it up in time
and 51.9% where we couldn't.

All sessions used agent-memos, so the audit can't tell us how the
same agents would have done without it. The results haven't been
independently verified.

[Read the audit and try it on your own sessions](ADHERENCE.md)

## Status

The [memo specification](spec/memo.md#versions) is at 1.0.
The `memo` command is still at 0.x. Its interface, configuration,
MCP tools and Go packages may change between releases.

[![orbit-online/agent-memos MCP server](https://glama.ai/mcp/servers/orbit-online/agent-memos/badges/score.svg)](https://glama.ai/mcp/servers/orbit-online/agent-memos)
