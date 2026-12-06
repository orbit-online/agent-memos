# Why memos

Each section expands on one point of the README.

## You own it

### Any agent

Every agent that runs commands or speaks MCP can make lookups, and they all
get the same answers. The embedded store [`memo/agent`](stores.md#embedagent)
recognises Claude Code, Claude Desktop, Codex, Gemini CLI, opencode, Crush,
Cline, Roo Code and Goose, so a memo can still target one of them when it
needs to. Instructions you write for one agent travel to the next one, while
the memory and rules features of agent vendors stay with the vendor.

### An open format

Stores, filters, lookups and answers are defined by a
[specification](../spec/memo.md), with a conformance suite and Alloy models
that check the specification's own claims. `memo` is one implementation of it.
Your instructions depend on the format, which anyone can implement again.

### Local and private

`memo` is one static binary that reads text files. It runs no service, needs
no account and sends nothing anywhere. The only programs it runs besides
itself are the injectors of the stores you configured.

### In sync everywhere

A store is a file, so a git repository holds it well. Every machine with the
checkout and the [config](config.md) loads the same memos, and so does every
agent on it. An organization gets everyone on the same page the same way: one
repository of stores, in everyone's config.

## Less context, more instructions

### A small start

An instruction file that loads at the start of a session, such as `AGENTS.md`
at the root of a repository, costs context in every session. With memo it
shrinks to one line that directs the agent to make its first lookup. The rest
loads when the work calls for it.

### Room for detail

An instruction file has a budget: every line costs context in every session,
so most of what you'd like to tell an agent never gets written. A memo costs
nothing until its work comes up. Detailed instructions for a rare task, a
single repository or one tool become affordable.

### Short memos

A line in an instruction file has to state when it applies: "In the API repo,
when you change the OpenAPI spec, ...". The filter of a memo states that, and
the scope line above it in the answer shows it to the agent. The text keeps only
the instruction.

### Reusable memos

A memo that holds one instruction can serve many kinds of work. A filter such as
`activity={coding,reviewing}` loads the same memo for both, and a memo about
commit messages loads for every repository. One small memo replaces the
copies an instruction file per project would need.

### Any combination

A notification can name several facets and several values of each:
`topic=go topic=nix activity=coding`. Every memo whose filter covers it loads,
so work that spans areas gets the memos of each, without a file written for
that combination.

### Per model and agent

Models have habits, and the fix for one model's habit is noise to another.
`memo` injects the agent, the model and its version on every lookup, so a memo
with the filter `model.name=opus model.version>=5` loads for Opus 5 and later
only. `memo` learns the model from a `--model` option on the command line of
the agent, or for Codex from each MCP call. Without either, or with an alias
such as `--model opus` that has no version, a memo for one model doesn't load
([`embed:agent`](stores.md#embedagent)). A memo can also target a transport,
or agents with a shell (`capability.shell=true`).

## Knowledge and processes

### Knowledge

Memos hold facts as well as instructions: how the network is laid out, which
service owns what, what a term means in your company. Filtered by topic, they
grow into a wiki that agents query for the part they need.

### Processes

A memo can describe a procedure step by step, and a step can be a lookup:
`memo:get:topic=release activity=changelog`. The agent follows it when it gets
there, so a process composes from other memos, each kept and reused on its own.

### Retrieval

Attribute names are typed: `string`, `path`, `boolean`, `number`, `version`
and the date and time types. A filter compares with `<`, `<=`, `>`, `>=`,
matches paths with globs, and takes any of a set of values with `{a,b}`.
[Types](../spec/memo.md#types) defines each.

### Keyed to context

A store can add attributes to every lookup through an
[injector](writing-stores.md#inject-an-attribute): a program whose output lines
are attributes. The embedded stores inject the date, the time, the working
directory, the operating system, the agent and its model. A store of your own
can inject the machine, the Go module, the git branch or anything a program
can find out, and memos filter on it without the agent naming it.

### Dated

The date and time are injected, so a filter can start or end a memo:
`date>=2026-12-15 date<=2027-01-05` for a code freeze. A memo can wait for a
day, queue work for the next session, or expire on its own.

### Discoverable

`memo list` prints every attribute name and value the stores use, each with
its documentation. The agent picks from them instead of guessing, and asks
for more only as the work turns.

### Lighter than skills

An agent loads a skill when the model decides a request matches the
description of the skill. Claude Code also loads one for files that match the
`paths` globs of the skill. The description stays in context for the whole
session, whether the skill loads or not.

A memo loads when a filter of the memo covers the lookup: any combination of
the date, the model, the agent, the path, the machine or whatever an injector
reports, a condition you can read and test. Until then it costs nothing. A
memo can be one line and loads beside others, and the steps of a skill can be
split into memos that other work reuses.

## Instructions that last

### Rationale

The `rationale` of a memo records why it exists: the mistake it fixes, the
decision behind it. It stays out of answers, next to the memo in its file.
Months later, the rationale shows whether the memo still matters.

### Provenance

A memo records where it came from: the session or commit it was written in.
The context of a memo can be examined long after it was written, to check that
it still applies and that it fixed what it was written for.

### Metadata

A line in an instruction file is only its text. A memo carries its filters,
its order relative to other memos (`before`, `after`), whether it's enabled,
its rationale and provenance, and `@` properties that extensions define.

### Readable diffs

The txtar format is plain text: a `-- NAME --` line starts each entry, and
nothing is quoted or escaped. A change to a memo reads in a diff as the
change it is.

### Checked like code

[`memo check`](cli.md#memo-check) reports problems and
[`memo lint`](cli.md#memo-lint) likely mistakes: a reference to a memo that
doesn't exist, a filter nothing can satisfy, a value without documentation.
The [language server](editors.md) shows them while you type in VS Code,
Neovim, Helix and Zed, and the GitHub action annotates them on a pull request.

### Explainable

The `SCOPE:` line above the blocks of an answer names the constraints that
loaded them, without those on attributes that are the same on every call.
[`memo show injected`](cli.md#memo-show) prints the attributes memo injects
into every lookup, and [`memo show disabled`](cli.md#memo-show) the memos the
config turns off. In an [editor](editors.md), hover over a `memo:get:` lookup
shows its answer, and go to definition leads to the memos it loads.

### Layered

The config lists stores in order. An organization's store, a team's and your
own load together, each kept by whoever owns it. To change a store you don't
own, the embedded ones included, name an edited copy in the config in its
place, or disable or exclude some of its memos there.

### Edited in place

Through the [MCP tools](mcp.md#editing-stores), an agent writes and changes
memos in the store they belong to, checked as it writes. A correction becomes
a memo with a filter and a rationale, rather than another line at the end of a
file.
