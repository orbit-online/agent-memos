# Setting up `memo`

Guide the user one step at a time. If they haven't asked for setup,
offer it and wait. Skip steps they've already completed. Only the user
changes the `memo` config. With file access and their permission, you
can save a store and update their agent's instruction file.

For each lookup below, pass the text to the MCP `get` tool as
`notification` or quote it after `memo get --` in a shell. For
example, `{"notification":"doc=config/keys"}` and
`memo get -- 'doc=config/keys'` request the same example config.
The `doc=` lookups work offline with `embed:docs` loaded.

**Choose one rule.** Ask what the user keeps reminding the agent to
do, when it matters and when it would get in the way. If they're
moving a rule out of an instruction file, locate the original wording.
Leave it there until you've checked delivery. If they only want startup
instructions, go straight to that step.

**Choose a store.** Check for an existing rule and reuse an appropriate
store if available. Have the user review someone else's instructions
and programs before loading the file or putting it where a config
glob could pick it up. Even a listing or ordinary check can run those
programs.

**Agree on a filter.** Get `topic=memo activity=authoring` before
drafting. Use the MCP `list` tool without a name, then with a `name`
for values. In a shell use `memo list` and `memo list -- NAME`.
Pick facts the agent can know before acting. For example, a migration
review has `topic=migrations activity=reviewing`. A reminder for that
task might be “Identify any data the rollback would fail to restore.”
Show the exact instruction, filter, descriptions of new terms and
proposed store. Get agreement before writing.

**Create a store if needed.**

- With MCP, call `create_store` with a file stem and a unique store
  name, for example `{"file":"migrations","name":"example/migrations"}`.
  Omit `dir` to create the file beside the config. Tell the user the
  returned `path`. For other locations get `doc=mcp/create_store`.
- With a shell, find the default config path in `memo --help`. Check
  whether the agent uses `--config` instead. Get
  `doc=first-memo/give-the-reminder-a-filter` for a complete example
  file. Adapt it to the agreed rule. Save it beside the config if you
  can, without overwriting an existing file. Otherwise give the user
  the file contents and path.

**Let the user enable the store.** Skip this step if the store already
loads. For a new store, check the result of `create_store` or follow
the shell route.

- If `loaded` is true, the new file is already selected, for example
  by a glob. There's no `entry` and nothing to add.
- If `config_text` is present, show the user the complete text and
  the returned `config` path at which to save it.
- For an existing config, show how to add the returned `entry` to
  `stores`, keeping the current list.
- With a shell, get `doc=config/keys` for a complete starting config
  and substitute the actual filename. For an existing config, check
  globs first and propose only the missing entry.

If Home Manager generates the config, have the user add the path to
`programs.agent-memos.settings.stores` if needed and apply the change.
Leave generated YAML alone. For details get `doc=install/home-manager`.
Wait for any necessary config change. With MCP, confirm the store is
available with `show` using its path.

**Save the agreed memo.** Skip this if you already saved the rule.
With MCP, use `show` to inspect the store and any memo you're changing.
Use `set_store` for new descriptions, including all `docs` items to
keep. Use `write_memo` with the slug, a `filter` pragma and the agreed
instructions. Include all pragmas and annotations to keep. Pass the
latest `hash` to each edit. If the file changed, read it again before
revising the edit. For argument examples get `doc=mcp/set_store` or
`doc=mcp/write_memo`. With a shell, edit the agreed store directly
if you have access. Otherwise supply the exact edit.

**Check the rule.** Run `check` and `lint` through MCP or `memo check`
and `memo lint` in the shell. Explain any findings. Use the normal
config for two separate lookups, one without a required fact and one
with it. For the example, use these notifications as the MCP
`notification` argument or run these commands.

```sh
memo get -- 'topic=migrations'
memo get -- 'topic=migrations activity=reviewing'
```

The reminder should appear only in the second answer. Correct malformed
calls and bring setup problems to the user. For a named report, get
its entry, for example `doc=problems/pragmas`. For a missing rule after
`OK` get `doc=troubleshooting/the-rule-is-missing-after-ok`.

**Offer startup instructions.** If the agent already starts with
`memo`, keep the existing setup and skip to the subagent and
verification steps. Otherwise ask whether the user wants that
behaviour. If they decline, stop here.

If they agree, get `session.phase=init` through the interface the
agent will use. Resolve reports before proceeding. If no text arrives,
check for missing built-ins, especially `embed:usage` and `embed:facets`.
Show the instruction blocks with their lookups intact. Omit `OK`,
`SCOPE:`, `MALFORMED:` and `BROKEN:` lines. Ask for explicit permission
to add the text to the agent's instruction file. With permission,
add it and preserve unrelated instructions. If you lack access, give
the user the text and destination.

**Claude Code subagents.** Offer the hook only when the user's rules
distinguish subagents and they use Bash or a manually registered MCP
server for lookups. Explain that rewriting tool inputs can cause new
permission prompts. The plugin already covers its own MCP `get` calls.
Get `doc=install/claude-code-subagents` for the settings. Only apply
the hook if the user approves that change.

**Verify delivery.** In a fresh session, check for the initial lookup
and listings. Stop there if the user only wanted startup instructions.
Otherwise have them try the matching task without mentioning `memo`.
Look for the task lookup that returned the rule before the agent acted.
A good result alone doesn't establish delivery. For an example get
`doc=start/verify-a-fresh-session`.

If the rule came from the instruction file, show the old unconditional
wording and ask for explicit permission to remove it once delivery works.
With permission, remove only that wording if you have access. Otherwise
identify the passage for the user. Check both tasks in fresh sessions
so the old instruction can't influence either result.
