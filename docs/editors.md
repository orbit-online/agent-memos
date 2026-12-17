# Editors

Every editor integration runs [`memo lsp`](cli.md#memo-lsp): the VS Code
and Zed extensions with the `memo` they bring, the others as `memo` on
`PATH`. The language server loads the stores of the config file, so memo
references and imports resolve across stores. For open store files, it
provides:

- a diagnostic for every [problem](problems.md) and warning, updated while the
  file is edited. Of the [problems of a call](problems.md#problems-of-a-call),
  it shows those of filters and static values: the language server runs no
  injector;
- quick fixes that ignore a warning on its line, in its memo or in the file
  ([`memo lint`](cli.md#memo-lint));
- completion of sections, keys, attribute names, values and memo references;
- an outline of the store's sections and its memos, with their entries;
- hover with the merged documentation of attribute names and values, and
  the answers of lookups;
- go to definition from a memo reference (`before`, `after`, `ALIAS/SLUG`)
  to its memo, from an import to its store, from an attribute name to where
  the stores type it, from a value to where they document it, and from a
  `memo:get:` lookup to the memos that cover its notification;
- references of an attribute name: every filter in the loaded stores that
  constrains it.

The language server asks the editor to watch the config file and the
directories of the stores it loads, and checks the open files again when one
of them changes on disk. VS Code and Zed do this as they are, and so does
Neovim on macOS and Windows. Helix and Neovim on Linux report no changes made
outside them: there, the stores are checked again at the next edit of an open
store file. Neovim on Linux can be set to report them ([Neovim](#neovim)).

To load other stores, pass `--config=PATH` or `--store=PATH` after `lsp`.

The integrations are in `editors/` in the repository.

| Editor | Highlighting |
|---|---|
| VS Code | semantic tokens, with a TextMate grammar as fallback |
| Neovim 0.11 or later | semantic tokens |
| Helix | the txtar tree-sitter grammar |
| Zed | the txtar tree-sitter grammar, with semantic tokens when enabled |

Every editor highlights the content of `…/instructions` entries as
Markdown: VS Code through its TextMate grammar, the others through the
`injections.scm` of their tree-sitter setup. In `…/instructions` entries, the
semantic tokens of the language server cover only the lookups.

## VS Code

The extension `orbit-online.agent-memos` in `editors/vscode` adds the
language `memo` for `*.memo` files. It brings `memo` on Windows, macOS and
Linux on x64 and arm64, and runs that one, whose version matches the
extension. On other platforms, such as Alpine Linux or 32-bit Arm, it runs
`memo` from `PATH`, so [install](install.md) `memo` there first.

VS Code installs the extension from the
[VS Code Marketplace](https://marketplace.visualstudio.com/items?itemName=orbit-online.agent-memos):
search for `orbit-online.agent-memos` in the Extensions view, or run

```console
$ code --install-extension orbit-online.agent-memos
```

VSCodium and other editors built on VS Code install it from
[Open VSX](https://open-vsx.org/extension/orbit-online/agent-memos) the same
way. Each [release](https://github.com/orbit-online/agent-memos/releases)
also has the packages, for **Extensions: Install from VSIX...**:
`agent-memos-TARGET-VERSION.vsix` with `memo` inside, for the targets
`win32-x64`, `win32-arm64`, `darwin-x64`, `darwin-arm64`, `linux-x64` and
`linux-arm64`, and `agent-memos-VERSION.vsix` without `memo`, for every other
platform. Each has an attestation of the workflow run that built it, which
`gh attestation verify FILE --owner orbit-online` checks. To
build it yourself, see the
[README of the extension](https://github.com/orbit-online/agent-memos/blob/main/editors/vscode/README.md).

With the YAML extension (`redhat.vscode-yaml`), VS Code also checks
`agent-memos/config.yaml` against the [config schema](config.md#schema).

A change to `agent-memos.path`, `agent-memos.config` or `agent-memos.args` restarts the language server.

### `agent-memos.path`

`agent-memos.path` sets the `memo` binary that the VS Code extension runs, by
name on `PATH` or as a path. Empty, the default, selects the `memo` of the
extension, or `memo` on `PATH` where the extension brings none.

```json
"agent-memos.path": "/home/u/.local/bin/memo"
```

### `agent-memos.config`

`agent-memos.config` sets the config file that the language server loads in
VS Code. An empty value, the default, selects the default config of `memo`. A
leading element `~` (`~` or `~/...`) is the home directory. A relative path is
relative to the first workspace folder.

```json
"agent-memos.config": "~/.config/agent-memos/config.yaml"
```

### `agent-memos.args`

`agent-memos.args` adds arguments after `memo lsp` in VS Code. It defaults to
none.

```json
"agent-memos.args": ["--store=/home/u/.config/agent-memos/go.memo"]
```

## Neovim

Copy `editors/neovim/memo.lua` into your config as `plugin/memo.lua`. It adds
the file type `memo` for `*.memo` files and enables `memo lsp` for it, with
`.git` as the root marker. For Markdown in instructions, also copy
`editors/neovim/queries/` into your config. Then build a txtar parser with
`tree-sitter build -o txtar.so` in a checkout of
[tree-sitter-txtar](https://github.com/FollowTheProcess/tree-sitter-txtar), and
put it on `runtimepath` as `parser/txtar.so`. To select stores, add arguments to
`cmd` in `plugin/memo.lua`:

```lua
cmd = { 'memo', 'lsp', '--config=/home/u/.config/agent-memos/config.yaml' },
```

On Linux, Neovim reports changes on disk to `memo lsp` only with this line in
the table of `plugin/memo.lua`:

```lua
capabilities = { workspace = { didChangeWatchedFiles = { dynamicRegistration = true } } },
```

Neovim then watches the directory of each store together with everything
below it, which stalls the editor for a store in a large directory, such as
`/nix/store` or the root of a big repository. With `inotifywait` (from
inotify-tools) on `PATH` it watches faster.

## Helix

1. Merge `editors/helix/languages.toml` into `~/.config/helix/languages.toml`.
2. Copy `editors/helix/runtime/` to `~/.config/helix/runtime/`.
3. Fetch and build the grammar:

   ```console
   $ hx --grammar fetch
   $ hx --grammar build
   ```

## Zed

The extension is not in the extension registry of Zed yet. Install it as a
dev extension: check out the branch `stable`, then in Zed open
**Extensions**, choose **Install Dev Extension** and pick `editors/zed`. On
`main` the extension pins no release and starts no language server.

The extension brings `memo` on Windows, macOS and Linux on x64 and arm64: it
downloads the archive of the `memo` release whose version matches the
extension, checks it against the SHA-256 that the extension holds for it, and
keeps `memo` in the work directory that Zed gives the extension. It never
runs `memo` from `PATH`; on other platforms it starts no language server.

For semantic tokens on top of the grammar, add this to the settings:

```json
"languages": { "memo": { "semantic_tokens": "combined" } }
```
