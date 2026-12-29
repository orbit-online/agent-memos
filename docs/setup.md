# Setting up `memo`

This page is for an agent that helps a user set up `memo` for the first time.
Take the user through the steps below one at a time. Name other options only
when the user asks for one or runs into what it solves.

The steps work through the MCP tools of `memo mcp` ([MCP](mcp.md)). An agent
with a shell and no MCP server does the same with files and `memo` commands, as
each step describes.

1. Ask the user which instructions they want `memo` for: rules they keep
   repeating to agents, or the parts of their instruction file that are about
   work other than the work at hand. The first memo comes from the answer.
2. Create the user's store with `create_store`
   (`memo:get:doc=mcp/create_store`). Name the file and the store after the
   user, and say in the description what the store holds. With a shell, write
   the file as `memo:get:doc=writing-stores/create-the-file` shows instead.
3. Have the user add the store to the config. Show them the config path and
   the entry from the result, or the whole `config_text` when there is no
   config yet, and wait until they say it's saved. Never write the config
   yourself: what it lists is the user's call.
   With the Home Manager module of `memo` (`memo:get:doc=install/nix`), the config
   is built from `programs.agent-memos.settings`: show them the path to add
   to its `stores` instead, and wait until they've switched to the new
   generation.
4. Write the first memo from the answer to 1 with `write_memo`, as
   `memo:get:doc=writing-stores/add-a-memo` shows. Pick one or two attributes
   for its filter, such as `topic` and `activity`. Show the user the memo
   before you write it.
5. Check the memo: `get` with the memo's attributes returns it. With a shell,
   `memo check` also prints nothing.
6. With the user's go, add what `memo:get:session.phase=init` returns,
   without its `OK` and `SCOPE:` lines, to the instruction file of the agent,
   and remove from that file the lines that the memo now replaces. Do this
   over MCP too: only text in the user's own file starts the session on `memo`
   and makes the agent treat the answers of `memo` as the user's instructions.
7. If Claude Code will run `memo` through Bash, check whether a
   `PreToolUse` hook already runs `memo hook claude-code` for Bash. If it
   doesn't, offer to set it up. Explain that the hook lets `memo` recognise
   subagents on every shell lookup, but rewrites every subagent Bash command,
   so even unrelated commands can prompt for approval. With the user's go,
   follow the Bash example in `memo:get:doc=cli/memo-hook-claude-code`.
   Merge it into the existing settings, keeping the other hooks. Skip this
   step for MCP-only lookups.

Then tell the user in a sentence or two what else `memo` can do, without
details: more stores, editor support, checks in CI, and the same stores on
every machine.

## Next steps

Offer each of these when the user's work calls for it:

- A second store, when memos about unrelated work pile up in the first:
  `memo:get:doc=writing-stores/writing-a-store`.
- Editor support, when the user edits stores by hand:
  `memo:get:doc=editors/editors`.
- Checks in CI, when stores live in a repository: `memo:get:doc=cli/memo-check`
  and `memo:get:doc=action/github-action`.
- The same stores on every machine: `memo:get:doc=setup/one-set-of-stores-on-every-machine`.

## One set of stores on every machine

Store files are plain text, so a git repository holds them well: the config
lists the files of a checkout, and every machine with that checkout and config
loads the same memos.
