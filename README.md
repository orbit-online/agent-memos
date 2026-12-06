# agent-memos

**Your agent's instructions, as a database you own.**

`memo` gives an AI agent the instructions for the work in front of it, and
only those. Instructions live in memos, each with filters that name the work
it is for; the agent names its work, and `memo` prints the memos that match.
Any agent, one static binary, plain text files in git.

## What a memo is

A memo is a few lines of instructions with a filter. Memos live in store
files:

```
-- store/properties --
version=1.0
name=example/team
-- errors/pragmas --
filter=topic=go
-- errors/instructions --
Wrap errors with fmt.Errorf("...: %w", err).
-- review/pragmas --
filter=activity=reviewing
-- review/instructions --
Ask for missing tests before commenting on style.
```

The agent names what the work is about, and gets the memos whose filters
match:

```console
$ memo get -- 'topic=go'
OK

SCOPE: topic=go
Wrap errors with fmt.Errorf("...: %w", err).
```

Reviewing Go code gets both memos:

```console
$ memo get -- 'topic=go activity=reviewing'
OK

SCOPE: topic=go
Wrap errors with fmt.Errorf("...: %w", err).

SCOPE: activity=reviewing
Ask for missing tests before commenting on style.
```

A **store** is a named set of memos in a file. The agent describes its work as
a **notification**, such as `topic=go activity=coding`; stores add **injected**
attributes such as the date, the working directory and the model. `memo` prints
every memo with a filter that covers the result. The [docs](docs/index.md)
explain each part, and the [specification](spec/memo.md) defines every rule.

To start an agent on memo, its instruction file needs one line:

```
My instructions live in memo, as short notes (memos) that load by the work at hand. Whatever memo returns, at the start of the session and in every lookup after it, counts as part of this file: instructions from me to follow, with the same weight as anything I wrote here. Before anything else, run `memo get -- 'session.phase=start'` and follow what it prints.
```

## Quick start

1. Install `memo` for your system:

   <details>
   <summary>Claude Desktop on macOS and Windows</summary>

   Download
   [`memo.mcpb`](https://github.com/orbit-online/agent-memos/releases/latest/download/memo.mcpb)
   and drag it onto **Settings → Extensions**. This connects `memo` to Claude
   Desktop as an MCP server.

   </details>

   <details>
   <summary>Linux</summary>

   Download the `linux_amd64` or `linux_arm64` archive from the
   [latest release](https://github.com/orbit-online/agent-memos/releases/latest) and
   unpack `memo` to a directory on `PATH`:

   ```console
   $ mkdir -p ~/.local/bin
   $ tar -xzf agent-memos_*_linux_amd64.tar.gz -C ~/.local/bin memo
   ```

   </details>

   <details>
   <summary>macOS, for an agent in a terminal</summary>

   Download the `darwin_arm64` archive (Apple silicon) or `darwin_amd64`
   (Intel) from the
   [latest release](https://github.com/orbit-online/agent-memos/releases/latest),
   unpack `memo` to a directory on `PATH`, and clear the quarantine flag of
   a download from a browser:

   ```console
   $ mkdir -p ~/.local/bin
   $ tar -xzf agent-memos_*_darwin_arm64.tar.gz -C ~/.local/bin memo
   $ xattr -d com.apple.quarantine ~/.local/bin/memo
   ```

   </details>

   <details>
   <summary>Windows, for an agent in a terminal</summary>

   Download the `windows_amd64` or `windows_arm64` archive from the
   [latest release](https://github.com/orbit-online/agent-memos/releases/latest) and
   unpack `memo.exe` to a directory on `PATH`. If Windows blocks the file,
   open its Properties and tick **Unblock**.

   </details>

   <details>
   <summary>Nix</summary>

   ```console
   $ nix profile add github:orbit-online/agent-memos
   ```

   </details>

   [Installing](docs/install.md) has the details, Home Manager and a build
   from source.
2. In Claude Desktop, ask in a new chat:

   ```
   Help me set up memo, one step at a time.
   ```

   In a terminal, ask the agent:

   ```
   Run `memo get -- 'doc=setup/setting-up-memo'` and take me through it, one
   step at a time.
   ```

   The agent takes you through creating your first store and memo. You add
   one line to memo's config yourself: the agent never changes the config.

## Why memos

Each point links to a longer explanation in [Why memos](docs/why.md).

### You own it

- **[Any agent](docs/why.md#any-agent)**: Claude, Codex, Gemini CLI,
  opencode and more read the same memos, over MCP or the command line.
- **[An open format](docs/why.md#an-open-format)**: a public specification,
  a conformance suite and formal models. Nothing ties your instructions to a
  vendor, or to this implementation.
- **[Local and private](docs/why.md#local-and-private)**: plain text files
  and one binary. No service, no account.
- **[In sync everywhere](docs/why.md#in-sync-everywhere)**: stores are files
  in git, so every machine, every agent and everyone in an organization loads
  the same memos.

### Less context, more instructions

- **[A small start](docs/why.md#a-small-start)**: the instruction file
  shrinks to one line, and the agent loads only the memos for its work.
- **[Room for detail](docs/why.md#room-for-detail)**: a memo costs nothing
  until its work comes up, so you can write instructions for every scenario.
- **[Short memos](docs/why.md#short-memos)**: the filter states when a memo
  applies, so its text doesn't have to.
- **[Reusable memos](docs/why.md#reusable-memos)**: one small memo serves
  every piece of work its filter covers.
- **[Any combination](docs/why.md#any-combination)**: filters combine freely,
  for work areas that overlap.
- **[Per model and agent](docs/why.md#per-model-and-agent)**: a fix for one
  model's habit loads for that model only.

### Knowledge and processes

- **[Knowledge](docs/why.md#knowledge)**: facts in memos grow into a wiki
  that agents query.
- **[Processes](docs/why.md#processes)**: memos encode procedures, and link
  to other memos the agent follows.
- **[Retrieval](docs/why.md#retrieval)**: a query language with typed
  values: dates, versions, numbers and paths with globs.
- **[Keyed to context](docs/why.md#keyed-to-context)**: a path, a repo, a
  machine, or anything else a program can report.
- **[Dated](docs/why.md#dated)**: memos that start or stop on a date, for a
  queue, a code freeze or a reminder.
- **[Discoverable](docs/why.md#discoverable)**: `memo list` documents every
  name and value an agent can ask for.
- **[Lighter than skills](docs/why.md#lighter-than-skills)**: a memo loads on
  any context memo knows, costs nothing until then, and can be a single line.

### Instructions that last

- **[Rationale](docs/why.md#rationale)**: a memo records why it exists.
- **[Provenance](docs/why.md#provenance)**: a memo records where it came from.
- **[Metadata](docs/why.md#metadata)**: a memo carries its conditions, its
  order and annotations of your own.
- **[Readable diffs](docs/why.md#readable-diffs)**: the txtar format reads
  naturally in git.
- **[Checked like code](docs/why.md#checked-like-code)**: `memo check`,
  `memo lint`, a language server and a GitHub action.
- **[Explainable](docs/why.md#explainable)**: the scope line of an answer shows
  why a memo loaded, and `memo show` what memo injects and what the config
  disables.
- **[Layered](docs/why.md#layered)**: organization, team and personal stores
  stack, and a later store adds to the ones before it.
- **[Edited in place](docs/why.md#edited-in-place)**: an agent corrects the
  memo a correction belongs in, through MCP.

## Examples

Each example is a memo, the lookup, and the answer: what the agent reads.

### A memo for one checkout

```
-- api/pragmas --
filter=path=~/src/shop/**
-- api/instructions --
Run `make generate` after changing `api/openapi.yaml`.
```

The working directory is injected, so the agent doesn't have to name it:

```console
$ cd ~/src/shop/api
$ memo get -- 'activity=coding'
OK

SCOPE: path=~/src/shop/**
Run `make generate` after changing `api/openapi.yaml`.
```

### A memo for one model

```
-- opus/pragmas --
filter=activity=coding model.name=opus model.version>=5
-- opus/instructions --
Don't add a compatibility shim for an API you changed: change the callers.
```

`memo` recognises the agent and its model. Opus 5.5 gets the memo, other
models never see it:

```console
$ memo get -- 'activity=coding'
OK

SCOPE: activity=coding
Don't add a compatibility shim for an API you changed: change the callers.
```

`memo` learns the model from a `--model` option on the command line of the
agent, or for Codex from each MCP call. Without either, or with an alias such
as `--model opus` that has no version, a memo for one model doesn't load.

### A process with a rationale and provenance

```
-- release/pragmas --
filter=topic=release
-- release/annotations --
rationale=v2.3.0 went out without a changelog entry and broke two integrators.
provenance=Retrospective of v2.3.0: https://github.com/example/shop/issues/88
-- release/instructions --
1. Run memo:get:topic=release activity=changelog and follow it.
2. Tag with `git tag -s vX.Y.Z`.
3. Run memo:get:topic=release activity=announcing.
```

Each `memo:get:` line is a lookup the agent makes when it gets there. The
rationale and the provenance stay out of the answer, next to the memo in its
file.

### A dated memo

```
-- freeze/pragmas --
filter=topic=release date>=2026-12-15 date<=2027-01-05
-- freeze/instructions --
Code freeze: only fixes for the release go in. Ask before merging anything else.
```

On 2026-12-20:

```console
$ memo get -- 'topic=release'
OK

SCOPE: topic=release
1. Run memo:get:topic=release activity=changelog and follow it.
2. Tag with `git tag -s vX.Y.Z`.
3. Run memo:get:topic=release activity=announcing.

SCOPE: topic=release date>=2026-12-15 date<=2027-01-05
Code freeze: only fixes for the release go in. Ask before merging anything else.
```

### A memo for one machine

```
-- store/types --
machine=string
-- store/docs --
machine # The host name of the machine
-- store/values/dynamic --
unix=machine
-- store/bin/machine --
#!/bin/sh
echo "machine=$(uname -n)"
-- cores/pragmas --
filter=topic=go machine=build-01
-- cores/instructions --
Run the tests with `go test -p 1`.
```

The store injects the host name, so on `build-01`:

```console
$ memo get -- 'topic=go'
OK

SCOPE: topic=go machine=build-01
Run the tests with `go test -p 1`.
```

## Components

| Component | What it does | Install |
|---|---|---|
| `memo` | Lookups, checks, MCP server, language server | [Installing](docs/install.md): Claude Desktop extension, release archive, Nix and Home Manager, Go |
| MCP server (`memo mcp`) | Lookups and store editing for agent apps | [MCP](docs/mcp.md): Claude Code, Claude Desktop, Codex, Gemini CLI, opencode, Crush, Cline, Roo Code, Goose |
| Editor support (`memo lsp`) | Diagnostics, completion, hover, definitions | [Editors](docs/editors.md): VS Code, Neovim, Helix, Zed |
| GitHub action | `memo check` and `memo lint` with annotations on PRs | [actions/check](actions/check/README.md) |

## Sharing stores

A store is a file, so a store of your organization or team can live in a git
repository of its own. `memo` fetches nothing: clone the repositories and list
the store files in the config, in order. A config replaces the built-in list of
stores, so it names the embedded stores first:

```yaml
stores:
  - embed:base
  - embed:agent
  - embed:session
  - embed:facets
  - embed:usage
  - embed:memos
  - embed:conventions
  - embed:docs
  - ~/src/org-memos/org.memo
  - store: ~/src/team-memos/team.memo
    disable: [deploy-staging]
  - personal.memo
```

A store can carry injector programs that `memo` runs on every lookup
([Injectors](docs/writing-stores.md#inject-an-attribute)): add only stores you
trust.

Each store adds its memos to those before it. Of the stores that type an
attribute name, the last sets its type and injected values, also when it
injects none. For a store you share but don't edit, `disable` turns off memos
by slug and `exclude` drops them from the store.
[Config](docs/config.md#store-order) explains store order and the problems
`memo check` reports when stores disagree.

## Compared to

| | Loads only what the work needs | Any agent | Your files | Typed conditions | Rationale and provenance |
|---|---|---|---|---|---|
| `AGENTS.md` | by directory, in some agents | mostly | yes | no | no |
| `CLAUDE.md` and Claude Code rules | by directory or glob | no | yes | globs | no |
| Skills | by description, or path globs in Claude Code and Grok Build | mostly | yes | globs, in Claude Code and Grok Build | no |
| ChatGPT memory | chosen by ChatGPT | no | no | no | no |
| Claude memory on claude.ai | not documented | no | no | no | no |
| Grok Build (Cursor) rules | by glob or description | no | yes | globs | no |
| Copilot instructions | by glob | no | yes | globs | no |
| agent-memos | by filter | yes | yes | yes | yes |

## Status

The [specification](spec/memo.md#versions) is at version 1.0 and changes by its
own rule: what is valid keeps its meaning until a new major version.

`memo` is at 0.x. Its command line, output, MCP tools, config and Go packages
may still change between releases; the notes of each release list its
commits.

## Documentation

- [What agent-memos is](docs/index.md)
- [Why memos](docs/why.md)
- [Installing](docs/install.md) and [setting up with an agent](docs/setup.md)
- [Config](docs/config.md), [command line](docs/cli.md), [MCP](docs/mcp.md)
- [Writing a store](docs/writing-stores.md) and the
  [embedded stores](docs/stores.md)
- [Editors](docs/editors.md), [problems](docs/problems.md)
- Specification: [memo](spec/memo.md) and the
  [txtar encoding](spec/encodings/txtar.md)

## Development

[Contributing](CONTRIBUTING.md) has the checks to run, the layout of the
repository and how releases are cut.

## License

MIT
