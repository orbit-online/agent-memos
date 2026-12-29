# Edit memo stores

Open a `.memo` file to get feedback as you type. The language server,
`memo lsp`, reads your configured stores alongside the files you have
open. That lets it offer a term from the team store while you're editing
a personal memo.

| Editor | How it gets the server |
| --- | --- |
| [VS Code or VSCodium](#vs-code-and-vscodium) | Bundled with platform-specific builds of the extension |
| [Zed](#zed) | Downloaded by the development extension |
| [Neovim](#neovim) or [Helix](#helix) | Your [installed command](install.md#install-the-command) on `PATH` |
| [Other LSP clients](#other-lsp-clients) | A local process running `memo lsp` |

## Check that the server is working

Open [migrations.memo](first-memo.md#give-the-reminder-a-filter).
In the filter, type an extra `=` so it reads
`filter=topic=migrations activity==reviewing`. Expect a `pragmas`
diagnostic on the operator. Undo the edit. The error should disappear
before you save.

Try completing a value after `topic=`. Hover over a documented term to
see its description. In a store that refers to another memo, try
Go to Definition on the reference or Find References on the memo.
The document outline helps you find a memo by slug. Which features
you see depends on the client.

A quick fix labelled **Ignore** adds a lint directive to the file.
Use it when you've decided to keep the warning's cause. It won't
repair an invalid filter.

## VS Code and VSCodium

Install `orbit-online.agent-memos` from the
[VS Code Marketplace](https://marketplace.visualstudio.com/items?itemName=orbit-online.agent-memos)
or [Open VSX](https://open-vsx.org/extension/orbit-online/agent-memos).
The extension targets VS Code 1.91 or later. Open a `.memo` file and
check the language mode is `memo`.

The Linux, macOS and Windows packages for x64 and ARM64 include the
executable. The generic VSIX looks for `memo` on `PATH`. If the editor
can't find it, set `agent-memos.path` to the full executable path.

To work against the [team review config](sharing.md#review-a-team-change),
add this setting to the workspace.

```json
{
  "agent-memos.config": "team-check.yaml"
}
```

Relative config paths start at the first workspace folder. A leading
`~/` refers to your home directory. Clear the setting to return to
the default config. The extension restarts the server when you change
its settings.

`agent-memos.path` and `agent-memos.args` are machine settings.
The latter takes an array of extra arguments after `lsp` and any
`--config` argument. A `--store` argument replaces the configured list.
The extension also supplies a schema for YAML clients that validate
`agent-memos/config.yaml`.

## Zed

Install the development extension from a local copy of
[`editors/zed` on the stable branch](https://github.com/orbit-online/agent-memos/tree/stable/editors/zed).
For example, from a directory where you want to keep the checkout, run

```sh
git clone --branch stable https://github.com/orbit-online/agent-memos.git
```

In Zed, choose **Install Dev Extension** and select
`agent-memos/editors/zed`. Open a `.memo` file. On first use the
extension downloads its pinned release from GitHub, checks the archive's
SHA-256 and starts the language server. If it reports that no release
is pinned, check the branch. The copy on `main` has no pin.

The extension selects a release for Linux, macOS or Windows on x86-64
or ARM64. There is no 32-bit x86 build. It uses its own copy even if
you already have a command on `PATH`.

## Neovim

For Neovim 0.11 or later, [install the command](install.md#install-the-command)
where Neovim can run it. Save
[`memo.lua`](https://github.com/orbit-online/agent-memos/blob/main/editors/neovim/memo.lua)
as `lua/memo.lua` under your Neovim config directory. Add this to
`init.lua`.

```lua
require('memo')
```

Open a `.memo` file and check that `:set filetype?` reports `memo`.
Try the [operator edit](#check-that-the-server-is-working) to check
diagnostics. The setup uses `.git` to find the workspace root.

For Markdown highlighting inside instructions, put a compiled
`txtar` Tree-sitter parser under `parser/` on the runtime path and
copy [the injection query](https://github.com/orbit-online/agent-memos/blob/main/editors/neovim/queries/memo/injections.scm)
to `queries/memo/injections.scm` there. You'll also need a Markdown
parser. The language server works without the parsers.

For example, to build the parser on Linux with Git, Node.js, the
Tree-sitter CLI and a C compiler, use the same grammar revision as
the Helix and Zed integrations. Run this in a fresh directory.

```sh
git clone https://github.com/FollowTheProcess/tree-sitter-txtar.git
cd tree-sitter-txtar
git checkout fe42e8d49bcfe523222ecdfb615cb9e545fa9aa6
tree-sitter generate
tree-sitter build -o txtar.so
```

Copy `txtar.so` to `parser/txtar.so` under your Neovim config directory.

### Enable file watching in Neovim

If a change in a closed team file leaves stale diagnostics in an open
file, you can opt into watch registration for the `memo` client.
Add this after `require('memo')` and before opening a store.

```lua
vim.lsp.config('memo', {
  capabilities = {
    workspace = {
      didChangeWatchedFiles = { dynamicRegistration = true },
    },
  },
})
```

Neovim needs a workspace folder for this. Try it in a Git checkout.
Check the [cost of watching directories](#when-another-store-changes)
before enabling it for a large tree.

## Helix

[Install the command](install.md#install-the-command) on `PATH`.
Merge [the language and grammar definitions](https://github.com/orbit-online/agent-memos/blob/main/editors/helix/languages.toml)
into `languages.toml` in your Helix config directory. Copy
[the two query files](https://github.com/orbit-online/agent-memos/tree/main/editors/helix/runtime/queries/memo)
to `runtime/queries/memo/` there.

With Git and a C compiler available, fetch and build the parser.

```sh
hx --grammar fetch
hx --grammar build
hx --health memo
```

Helix can fetch grammars for all the languages it knows. To limit this
build to `txtar`, put `use-grammars = { only = ["txtar"] }` at the
top of `languages.toml`, before any table, for the duration of the
build. Restore your previous selection afterwards.

In the health output, look for the path to `memo`, a Tree-sitter parser
and highlight queries. Open a `.memo` file and try the
[diagnostic check](#check-that-the-server-is-working).

## Other LSP clients

Associate `.memo` files with language ID `memo`. Start `memo` with
argument `lsp` over standard input and output. For a separate config,
pass `--config=PATH` as a second argument. Use an absolute path if the
client chooses the server's working directory.

The server accepts full-document changes. It chooses UTF-8 positions
when the client offers them and otherwise uses UTF-16. Enable semantic
tokens for highlighting within filters and lookups.

## Why a preview differs from a lookup

With the [migration rule](first-memo.md#give-the-reminder-a-filter)
loaded, open a new `preview.memo` file in the same editor workspace.
Try this without saving. If you copied the example from an offline
lookup, `memo` removed the backticks to keep the example from running.
Put one backtick at each end of the final line before you try the hover.

```text
-- store/properties --
version=1.0
name=example/preview
-- store/docs --
activity=planning # Deciding how to carry out a change
-- preview-review/pragmas --
filter=activity=planning
-- preview-review/instructions --
`memo:get:topic=migrations activity=reviewing`
```

Hover over the lookup. The answer should include the rollback reminder.
Discard the scratch buffer when you're done.

The preview uses static values and open buffers, including unsaved
edits. The language server never runs injector programs. It also
analyses open stores outside your config, so a reference can resolve
while its target is open and break when you close it.

For a live comparison, check that the config loads the migration store.
Once you trust the configured stores, try the same lookup through the
agent's usual interface. Compare the result with
[the facts supplied at runtime](customise.md).

## When another store changes

If your editor supports dynamic watch registration and relative
patterns, the server asks it to watch the config and the directories
containing loaded store files. For `.memo` files it requests one
`*.memo` pattern per directory. Changing a neighbour can trigger a
fresh analysis and diagnostics for every open store.

An editor may watch a whole directory tree to service a pattern.
Keep stores in dedicated directories if the editor starts consuming
too many file watches or spending time on unrelated changes. A glob
that matches no files yet may leave the server without a watch on that
directory. Missing directories are skipped.

To check updates, use a disposable copy of the
[team setup](sharing.md#review-a-team-change). Point the language
server at `team-check.yaml`. Open a new `watch.memo` with these contents.

```text
-- store/properties --
version=1.0
name=example/watch
-- store/imports --
import=example/migrations
```

Keep `watch.memo` open and `team/migrations.memo` closed in the editor.
In another program, change `name=example/migrations` in the latter to
`name=example/renamed` and save. Expect an `import` diagnostic in
`watch.memo`. Restore the name and look for the diagnostic to clear.
If the editor doesn't send file events, reopen the store or restart
the language server.
