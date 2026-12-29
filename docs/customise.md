# Adapt memo to your projects

The [Roster rule](sharing.md#add-a-rule-for-one-project) asks the
agent to check `profile.sql` whenever a migration affects the membership
directory. It works when you type `project=roster`. Who should supply
that fact during a real review?

- If you name the project in conversation,
  [teach the agent the name](#teach-the-agent-a-new-name).
- If one config serves only Roster, [set a fixed value](#use-a-fixed-project).
- If you run the CLI in several projects,
  [detect the project in the working directory](#detect-the-project-in-a-directory).

Pick one approach to start. Try `memo show injected`, or the MCP
`injected` tool, to see what your setup already supplies.

## Teach the agent a new name

Adding a rule that uses `project` makes the name discoverable. Try
`memo list` and then `memo list -- project` with
[the Roster store](sharing.md#add-a-rule-for-one-project) loaded. The
second listing should include this entry.

```text
project=roster # The membership directory
```

Look at the listings in the agent's startup instructions. If the agent
only lists the usual topics and activities, add one more lookup there.
For a shell agent, add `memo list -- project` alongside the other
listing commands. For MCP, ask the agent to call `list` with `name` set
to `project` at startup.

Try a new session. Ask for a review of a migration in the membership
directory. Look for `project=roster` in the same call as
`topic=migrations activity=reviewing`. If the agent knows the project
only after reading the change, it can look up all three facts then.

## Use a fixed project

If you use a config exclusively for [Roster](sharing.md#add-a-rule-for-one-project),
save this as `local-project.memo` beside it. It supplies the same project
in every directory where you use the config. For the project rule
offline, get `doc=sharing/add-a-rule-for-one-project`.

```text
-- store/properties --
version=1.0
name=example/local-project
-- store/types --
project=string
-- store/values/static --
project=roster
```

Add `- local-project.memo` after `- team/roster.memo` in the
[team example](sharing.md#add-a-rule-for-one-project). Both files
declare a type for `project`. The last one supplies its automatic
values, so reversing those entries would lose the fixed value.

Run `memo show injected` and look for `project=roster`. Then run
`memo get -- 'topic=migrations'`. Expect the profile check, even
though the scope doesn't mention the fixed project. Static values
[drop out of the scope](matching.md#what-a-scope-tells-you).

## Detect the project in a directory

For this Unix CLI example, start with the [team's migration and Roster stores](sharing.md#add-a-rule-for-one-project)
and the `roster` directory from that example. The project rule and
query are available offline at `doc=sharing/add-a-rule-for-one-project`.
Save a file named `project.txt` in the `roster` directory with a single
line, `roster`, ending in a newline. Leave its parent without a
`project.txt`.

An **injector** is a program that prints facts for `memo` to add to
a call. Read the script before enabling the store. It runs with the
environment and working directory of `memo` during lookups and ordinary
checks. The MCP store editing tools leave program and injector sections
locked. Use a text editor for this change.

Save this as `local-project.memo` beside the config. If you tried the
fixed project, replace that example's contents with these.

```text
-- store/properties --
version=1.0
name=example/local-project
-- store/types --
project=string
-- store/values/dynamic --
unix=detect-project
-- store/bin/detect-project --
#!/bin/sh
if [ -f ./project.txt ] && IFS= read -r project < ./project.txt && [ "$project" = roster ]; then
    printf '%s\n' 'project=roster'
fi
```

The program reads the first line as data. It prints a single known
attribute if the line matches. It never runs the file's contents.

In your config, check that `- local-project.memo` appears once, after
`- team/roster.memo`. A store that injects `project` has to declare its
type, and the last declaration [determines which values survive](matching.md#how-stores-combine).

From the parent of `roster`, run the same review twice.

```sh
memo show injected
memo get -- 'topic=migrations activity=reviewing'
(
  cd roster || exit 1
  memo show injected
  memo get -- 'topic=migrations activity=reviewing'
)
```

The first review gets the usual rollback reminder. Inside `roster`,
look for `project=roster` among the injected values and the extra
instruction to check `profile.sql` in the answer.

This detector looks only in the current directory. It won't recognise
a subdirectory of `roster`. An MCP server can also run in a different
directory from the agent's shell. Use the server's `injected` tool to
check before relying on the result there. To stop running the detector,
remove its config entry and check that no glob still loads the file.

## Change a built-in instruction

First find the smallest change that works. If one shared instruction
doesn't apply, you can [exclude its slug](sharing.md#skip-one-shared-rule)
from an `embed:` entry just as you can from a file. If you want one
extra rule, [put it in your own store](rules.md#add-a-personal-memo).
Both approaches leave the other built-in instructions free to update.

For a more extensive change, make an editable copy. Suppose your team
has its own naming conventions for memos. Inspect the built-in store
with `memo dump embed:conventions` or the MCP `dump` tool. To keep a
copy, run the following in the config directory after making sure the
destination doesn't already exist.

```sh
memo dump embed:conventions > conventions.memo
```

Replace `- embed:conventions` with `- conventions.memo` in the same
position in your config. Keep the store's internal name and its imports.
If you load both copies you'll get a `duplicate-store` report.

Edit the copy, then check what the agent will read when it writes a memo.

```sh
memo check
memo lint
memo get -- 'topic=memo activity=authoring'
```

Your file stays as you wrote it when you upgrade. After an upgrade,
compare it with a fresh `memo dump embed:conventions` before bringing
over changes. To return to the shipped version, restore the original
config entry and make sure no glob still loads your copy.

## Change what the agent reads at startup

If an instruction genuinely belongs at the start of every session, put
`filter=session.phase=start` in its pragmas. For a task-specific rule,
use a fact the agent will learn while working. Otherwise the agent
will keep reading the rule even on unrelated tasks.

To inspect what a new session will receive, use
`memo get -- 'session.phase=start'` or send the same notification to
the MCP `get` tool. Changes to ordinary memos take effect on the next
lookup. If you change a memo that supplies `session.phase=init` text,
the copy already in the agent's instruction file stays as it was.
[Review the startup text again](start.md#start-each-session-with-memo)
and update the affected passage with permission.
