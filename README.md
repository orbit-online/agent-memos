# agent-memos

**Conditional, composable, maintainable agent instructions**

Write a thousand instructions, and the agent reads the ten that apply. It
tells `memo` what it is working on and gets back the memos that fit. A memo
is a few lines, written once and loaded wherever it applies; everything else
stays out of the context. Stores of memos are plain text in git, with a
checker, a linter and a language server behind them. Any agent, any model,
one static binary.

- [What a memo is](#what-a-memo-is)
- [Quick start](#quick-start)
- [Why memos](#why-memos)
- [Sharing stores](#sharing-stores)
- [Examples](#examples)
- [Components](#components)
- [Status](#status)
- [Documentation](#documentation)
- [GitHub action](docs/action.md)

## What a memo is

A memo is a few lines of instructions with a filter. Memos live in store
files:

```editorconfig
-- store/properties --
version=1.0
name=example/team
-- errors/pragmas --
filter=language=golang
-- errors/instructions --
Wrap errors with fmt.Errorf("...: %w", err).
Start the message with what the function was doing.
-- review/pragmas --
filter=language=golang activity=reviewing
-- review/instructions --
Offer to write missing tests before commenting on style.
Leave formatting to gofmt.
```

Asked for work on Go code, the agent first gets the memos for Go:

> **User**: The upload client gives up on the first timeout. Add a retry.

```console
$ memo get -- 'language=golang'
OK

SCOPE: language=golang
Wrap errors with fmt.Errorf("...: %w", err).
Start the message with what the function was doing.
```

> **Agent**: Done. `Upload` tries three times, then returns
> `fmt.Errorf("upload %s: %w", name, err)`.

A review of Go code gets both memos:

> **User**: Review the pull request with the new parser.

```console
$ memo get -- 'language=golang activity=reviewing'
OK

SCOPE: language=golang
Wrap errors with fmt.Errorf("...: %w", err).
Start the message with what the function was doing.

SCOPE: language=golang activity=reviewing
Offer to write missing tests before commenting on style.
Leave formatting to gofmt.
```

> **Agent**: `Parse` has no test for empty input. Shall I write one before I
> go through the rest?

In an instruction file such as `AGENTS.md` or `CLAUDE.md`, the same two
instructions carry their conditions as prose:

```markdown
When writing Go, wrap errors with fmt.Errorf("...: %w", err), and start the
message with what the function was doing.

When reviewing Go code, offer to write missing tests before commenting on
style, and leave formatting to gofmt.
```

Both are in context in every session, whatever the work, and the agent has to
judge which "when" holds. The agent also read them once, at the start of the
session, which can be hundreds of thousands of tokens before the review
begins. In a memo the "when" is the filter: the instruction arrives when the
work does, under the `SCOPE:` line that says why.

## Quick start

1. Install `memo` for your agent:

   <details>
   <summary>Antigravity CLI</summary>

   ```sh
   agy plugin install https://github.com/orbit-online/agent-memos
   ```

   </details>

   <details>
   <summary>Claude Code</summary>

   In a session:

   ```
   /plugin install memo --marketplace orbit-online/agent-memos
   ```

   </details>

   <details>
   <summary>Claude Desktop</summary>

   Download [`memo.mcpb`](https://github.com/orbit-online/agent-memos/releases/latest/download/memo.mcpb) and drag it onto **Settings → Extensions**

   </details>

   <details>
   <summary>Codex</summary>

   ```sh
   codex plugin marketplace add orbit-online/agent-memos
   codex plugin add memo@agent-memos
   ```

   </details>

   <details>
   <summary>Copilot CLI</summary>

   ```sh
   copilot plugin marketplace add orbit-online/agent-memos
   copilot plugin install memo@agent-memos
   ```

   </details>

   <details>
   <summary>Gemini CLI</summary>

   ```sh
   gemini extensions install https://github.com/orbit-online/agent-memos
   ```

   </details>

   <details>
   <summary>Grok Build</summary>

   ```sh
   grok plugin marketplace add orbit-online/agent-memos
   grok plugin install memo --trust
   ```

   </details>

   <details>
   <summary>OpenClaw</summary>

   ```sh
   git clone https://github.com/orbit-online/agent-memos
   openclaw plugins install --link ./agent-memos --force --accept-capabilities
   ```

   </details>

   <details>
   <summary>Paseo</summary>

   On the machine that runs the daemon:

   ```sh
   paseo plugin install github:orbit-online/agent-memos:paseo
   ```

   </details>

   Each connects `memo` to the agent as an MCP server, on Linux, macOS and
   Windows. Paseo gets `memo` once you allow the download in the settings of
   the plugin.

   [Any other agent](docs/install.md#any-other-agent) has the steps for
   opencode, Crush, Cline, Roo Code and Goose. An agent that is not listed
   needs `memo mcp` registered as an MCP server by hand. To install the
   command, follow the guide below that matches your OS:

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
   <summary>macOS</summary>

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
   <summary>Windows</summary>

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

   [Installing](docs/install.md) has the details of each, Home Manager and a
   build from source.
2. Start a session. An agent that has `memo` as an MCP server (every install
   in the list of step 1) finds that there is no config yet and offers to
   set `memo` up with you. If it doesn't, ask:

   ```
   Help me set up memo, one step at a time.
   ```

   An agent that only has the `memo` command needs the lookup spelled out:

   ```
   Run `memo get -- 'doc=setup/setting-up-memo'` and take me through it, one
   step at a time.
   ```

The agent takes you through creating your first store and memo. You add one
line to the config of `memo` yourself: the agent never changes the config. The
setup ends with a short text in the instruction file of the agent, such as
`AGENTS.md` or `CLAUDE.md`, which starts every session on `memo`.
`memo get -- 'session.phase=init'` prints that text.

## Why memos

- **Less context**: a memo costs no context until the work comes up. The
  instruction file shrinks to a few lines.
- **Relevant instructions**: memos load when the work begins, right before
  the agent acts on them.
- **Composable**: one memo serves coding and reviewing alike, and a memo can
  look up other memos.
- **Rationale and provenance**: a memo records why it exists and where it came
  from, outside the answer.
- **Layered stores**: organization, team and personal stores load together,
  each maintained by its owner.
- **Checked like code**: `memo check`, `memo lint`, a language server and a
  GitHub action. An agent edits memos over MCP, checked as it writes.
- **Open and extensible**: a public specification with a conformance suite,
  open to other encodings than txtar and to extensions under `@` names.

`memo` works together with the other ways to instruct an agent. The instruction
file starts every session and holds the few lines that bring `memo` in, skills
bring their scripts and assets, and `memo` adds the instructions that depend on
the work at hand. How they differ:

| | Loads only when needed | Loading conditions beyond file paths | Works in any agent | Loads without the agent asking |
|---|:-:|:-:|:-:|:-:|
| Instruction file (`AGENTS.md`) | ❌ | ❌ | ✅ | ✅ |
| Path rules (Claude Code, Grok Build, Copilot) | ✅ | ❌ | ❌ | ✅ |
| Skills | ✅ | ❌ | ✅ | ❌ |
| agent-memos | ✅ | ✅ | ✅ | ❌ |

## Sharing stores

A store is a plain file, so an organization or a team can keep its stores in a
git repository. `memo` downloads nothing: clone the repository, and add its
store files to the `stores` list of the config.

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
  - ~/src/org-memos/org.memo          # from the repository of the organization
  - store: ~/src/team-memos/team.memo # from the team, without one of its memos
    exclude: [deploy-staging]
  - personal.memo                     # next to config.yaml
```

- The list replaces the one built into `memo`, so it starts with the embedded
  stores.
- Stores load in the order of the list.
- `exclude` leaves out single memos of a store.
- Where two stores define the same attribute name differently, the later one
  wins and `memo check` reports it.
- A store can carry programs that `memo` runs on every lookup
  ([Injectors](docs/writing-stores.md#inject-an-attribute)). Add only stores
  you trust.

[Config](docs/config.md) has every key and the problems `memo check` reports.

## Editor support

`memo lsp` is the language server for store files. It reports the problems
and warnings of a store while you edit it, completes sections, keys, attribute
names, values and memo references, shows documentation and the answers of
lookups on hover, and goes from a memo reference to its memo. It loads the
stores of the config, so references resolve across stores.

| Editor | Install | `memo` |
|---|---|---|
| VS Code, VSCodium | The extension `orbit-online.agent-memos`, from the [VS Code Marketplace](https://marketplace.visualstudio.com/items?itemName=orbit-online.agent-memos) or [Open VSX](https://open-vsx.org/extension/orbit-online/agent-memos) | Comes with the extension |
| Zed | The dev extension in `editors/zed` | Downloaded by the extension |
| Neovim 0.11 or later | `editors/neovim/memo.lua`, copied into your config | From `PATH` |
| Helix | `editors/helix/`, merged into your config | From `PATH` |

[Editors](docs/editors.md) has the steps for each editor, the settings and
what each one highlights.

## Examples

Each example is a memo, the lookup, and the answer: what the agent reads.

### A memo for one checkout

```editorconfig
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

```editorconfig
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

`memo` finds the model by looking at how the agent that runs it was started:
an agent started with `--model` shows it there. Codex sends the model with
each MCP call instead. For an agent started without the option, or with an
alias such as `--model opus` that has no version, a memo for one model
doesn't load.

### A process with a rationale and provenance

```editorconfig
-- release/pragmas --
filter=topic=release
-- release/annotations --
rationale=v2.3.0 went out without a changelog entry and broke two integrators.
provenance=Retrospective of v2.3.0: https://github.com/example/shop/issues/88
-- release/instructions --
1. Run `memo:get:topic=release activity=changelog` and follow it.
2. Tag with `git tag -s vX.Y.Z`.
3. Run `memo:get:topic=release activity=announcing`.
```

Each `memo:get:` line is a lookup the agent makes when it gets there. The
answer leaves out the rationale and the provenance. They are for whoever
maintains the memo, and for a later judgement of whether it still applies.

### A dated memo

```editorconfig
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
1. Run `memo:get:topic=release activity=changelog` and follow it.
2. Tag with `git tag -s vX.Y.Z`.
3. Run `memo:get:topic=release activity=announcing`.

SCOPE: topic=release date>=2026-12-15 date<=2027-01-05
Code freeze: only fixes for the release go in. Ask before merging anything else.
```

### A task queued for a later session

```editorconfig
-- entry-2026-12-15-certificate/pragmas --
filter=session.phase=start date>=2027-01-10
-- entry-2026-12-15-certificate/instructions --
Queued on 2026-12-15: the certificate of staging expires on 2027-01-17.
Offer to renew it, and delete this memo once that is done.
```

Until 2027-01-10 no session sees the memo. From that day on, the answer every
session starts with ends on it, until a session deletes it:

```
SCOPE: session.phase=start date>=2027-01-10
Queued on 2026-12-15: the certificate of staging expires on 2027-01-17.
Offer to renew it, and delete this memo once that is done.
```

### A memo for one machine

```editorconfig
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
filter=language=golang machine=build-01
-- cores/instructions --
Run the tests with `go test -p 1`.
```

The store injects the host name, so on `build-01`:

```console
$ memo get -- 'language=golang'
OK

SCOPE: language=golang machine=build-01
Run the tests with `go test -p 1`.
```

## Components

agent-memos is the project, `memo` is the command it ships.

| Component | What it does | Install |
|---|---|---|
| `memo` | Lookups, checks, MCP server, language server | [Installing](docs/install.md): plugins and extensions for agents, release archives, Nix and Home Manager, Go |
| MCP server (`memo mcp`) | Lookups and store editing for agent apps | [MCP](docs/mcp.md): Claude Code, Claude Desktop, Codex, Gemini CLI, opencode, Crush, Cline, Roo Code, Goose |
| Editor support (`memo lsp`) | Diagnostics, completion, hover, definitions | [Editors](docs/editors.md): VS Code, Neovim, Helix, Zed |
| GitHub action | `memo check` and `memo lint` with annotations on PRs | [GitHub action](docs/action.md) |

## Status

The [specification](spec/memo.md#versions) is at version 1.0 and changes by its
own rule: what is valid keeps its meaning until a new major version.

`memo` is at 0.x. Its command line, output, MCP tools, config and Go packages
may still change between releases; the notes of each release list its
commits.

## Documentation

- [What agent-memos is](docs/index.md)
- [Installing](docs/install.md) and [setting up with an agent](docs/setup.md)
- [Config](docs/config.md), [command line](docs/cli.md), [MCP](docs/mcp.md)
- [Writing a store](docs/writing-stores.md) and the
  [embedded stores](docs/stores.md)
- [Editors](docs/editors.md), the [GitHub action](docs/action.md),
  [problems](docs/problems.md)
- Specification: [memo](spec/memo.md) and the
  [txtar encoding](spec/encodings/txtar.md)
