# Editors

Every editor integration runs [`memo lsp`](cli.md#memo-lsp), so `memo` has to
be on `PATH`. The language server loads the stores of the config file, so memo
references and imports resolve across stores. It checks open store files as
you type, with every [problem](problems.md) and likely mistake as a diagnostic.
It also completes sections, keys, attribute names, values and memo references,
shows definitions and lookup answers on hover, and goes to the definition of a
`before`, `after` or import.

To load other stores, pass `--config=PATH` or `--store=PATH` after `lsp`.

The integrations are in `editors/` in the repository.

| Editor | Highlighting |
|---|---|
| VS Code | semantic tokens, with a TextMate grammar as fallback |
| Neovim 0.11 or later | semantic tokens |
| Helix | the txtar tree-sitter grammar |
| Zed | the txtar tree-sitter grammar, with semantic tokens when enabled |

## VS Code

The extension `agent-memos` in `editors/vscode` adds the language `memo` for
`*.memo` files. Build and install it:

```console
$ cd editors/vscode
$ npm ci
$ npm run package
```

Then install the `.vsix` file that this writes with **Extensions: Install from
VSIX...**.

With the YAML extension (`redhat.vscode-yaml`), VS Code also checks
`agent-memos/config.yaml` against the [config schema](config.md#schema).

### `agent-memos.path`

`agent-memos.path` sets the `memo` binary that the VS Code extension runs, by
name on `PATH` or as a path. It defaults to `memo`.

```json
"agent-memos.path": "/home/u/.local/bin/memo"
```

### `agent-memos.config`

`agent-memos.config` sets the config file whose stores the language server in
VS Code loads. Empty, the default, selects the default config of `memo`. A
leading `~` is the home directory. A relative path is relative to the first
workspace folder.

```json
"agent-memos.config": "~/.config/agent-memos/config.yaml"
```

### `agent-memos.args`

`agent-memos.args` adds arguments after `memo lsp` in VS Code. It defaults to
none.

```json
"agent-memos.args": ["--store=/home/u/.config/agent-memos/go.memo"]
```

A change to any of the three settings restarts the language server.

## Neovim

Copy `editors/neovim/memo.lua` into your config as `plugin/memo.lua`. It adds
the file type `memo` for `*.memo` files and enables `memo lsp` for it, with
`.git` as the root marker. To pick stores, add arguments to its `cmd`:

```lua
cmd = { 'memo', 'lsp', '--config=/home/u/.config/agent-memos/config.yaml' },
```

## Helix

Helix highlights with the txtar tree-sitter grammar, since it uses no semantic
tokens.

1. Merge `editors/helix/languages.toml` into `~/.config/helix/languages.toml`.
2. Copy `editors/helix/runtime/` to `~/.config/helix/runtime/`.
3. Fetch and build the grammar:

   ```console
   $ hx --grammar fetch
   $ hx --grammar build
   ```

## Zed

In Zed, open **Extensions**, choose **Install Dev Extension** and pick
`editors/zed`. For semantic tokens on top of the grammar, add this to the
settings:

```json
"languages": { "memo": { "semantic_tokens": "combined" } }
```
