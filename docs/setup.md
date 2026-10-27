# Setting up memo

This page is for an agent that helps a user set up memo for the first time.
Take the user through the steps below one at a time and stop once the first
memo works. memo has many options, and a first setup needs few of them: name
the others only when the user asks for one or runs into what it solves.

1. Ask the user which instructions they want memo for: rules they keep
   repeating to agents, or the parts of their instruction file that are about
   work other than the work at hand. The first memo comes from the answer.
2. Check that memo runs: `memo --version`. When it doesn't, help the user
   install it (`memo:get:doc=install/installing`).
3. Write one store with one memo from the answer to 1, as
   `memo:get:doc=writing-stores/create-the-file` and
   `memo:get:doc=writing-stores/add-a-memo` show. Pick one or two attributes
   for its filter, such as `topic` and `activity`. Show the user the store
   before you write it.
4. Create the config file at the default path
   (`memo:get:doc=config/location`), listing the embedded stores and then the
   new store, as `memo:get:doc=writing-stores/create-the-file` shows.
5. Check the store: `memo check` prints nothing, and `memo get` with the
   memo's attributes prints the memo.
6. With the user's go, add the line of `memo:get:doc=index/starting-an-agent`
   to the agent's instruction file, and move the lines the memo now holds out
   of that file.

Then tell the user in a sentence or two what else memo can do, without
details: more stores, an agent without a shell, editor support, checks in CI,
and the same stores on every machine.

## Next steps

Offer each of these when the user's work calls for it:

- A second store, when memos about unrelated work pile up in the first:
  `memo:get:doc=writing-stores/writing-a-store`.
- MCP, for an agent that can't run commands:
  `memo:get:doc=mcp/connecting-a-client`.
- Editor support, when the user edits stores by hand:
  `memo:get:doc=editors/editors`.
- Checks in CI, when stores live in a repository: `memo:get:doc=cli/memo-check`
  and the action `actions/check` in the repository.
- The same stores on every machine: `memo:get:doc=setup/one-set-of-stores-on-every-machine`.

## One set of stores on every machine

Stores are plain files, so a git repository holds them well, and a config that
lists them by glob (`memo:get:doc=config/stores`) picks up new stores without
changes.
