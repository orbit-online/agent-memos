# Editor support

Every editor here runs `memo lsp`, so `memo` has to be on PATH. The
server loads the stores of memo's config file, so references and
definitions resolve across stores, and checks open files as you type.
Pass `--config=PATH` or `--store=PATH` after `lsp` to pick other stores.

| Editor | Diagnostics, completion, hover, definition | Highlighting |
|---|---|---|
| VS Code (`vscode/`) | `memo lsp` | semantic tokens, a TextMate fallback |
| Neovim 0.11+ (`neovim/memo.lua`) | `memo lsp` | semantic tokens |
| Helix (`helix/`) | `memo lsp` | the txtar tree-sitter grammar (Helix uses no semantic tokens) |
| Zed (`zed/`) | `memo lsp` | the txtar grammar; semantic tokens with `"semantic_tokens": "combined"` |

- **VS Code**: see `vscode/README.md`.
- **Neovim**: copy `neovim/memo.lua` into your config (`plugin/memo.lua`).
- **Helix**: merge `helix/languages.toml` into
  `~/.config/helix/languages.toml`, copy `helix/runtime/` to
  `~/.config/helix/runtime/`, then `hx --grammar fetch` and
  `hx --grammar build`.
- **Zed**: Extensions, Install Dev Extension, pick `zed/`. For semantic
  tokens on top of the grammar's highlighting, in settings:

  ```json
  "languages": { "memo": { "semantic_tokens": "combined" } }
  ```

Helix and Zed use [tree-sitter-txtar](https://github.com/FollowTheProcess/tree-sitter-txtar),
pinned to the same commit in both.

`editors/test MEMO` checks the Neovim, Helix and Zed setups against the
memo binary MEMO; CI runs it.
