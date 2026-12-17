# Editor support

Every editor here runs `memo lsp`. The VS Code extension brings `memo`
on Windows, macOS and Linux on x64 and arm64; for the other editors and
platforms, `memo` has to be on PATH. The server loads the stores of memo's config file, so references and
definitions resolve across stores, and checks open files as you type.
Pass `--config=PATH` or `--store=PATH` after `lsp` to pick other stores.

| Editor | Diagnostics, completion, hover, definition, references, outline | Highlighting |
|---|---|---|
| VS Code (`vscode/`) | `memo lsp` | semantic tokens, a TextMate fallback |
| Neovim 0.11+ (`neovim/`) | `memo lsp` | semantic tokens, Markdown with a txtar parser |
| Helix (`helix/`) | `memo lsp` | the txtar tree-sitter grammar (Helix uses no semantic tokens) |
| Zed (`zed/`) | `memo lsp` | the txtar grammar; semantic tokens with `"semantic_tokens": "combined"` |

- **VS Code**: see `vscode/README.md`.
- **Neovim**: copy `neovim/memo.lua` into your config (`plugin/memo.lua`).
  For Markdown in instructions, copy `neovim/queries/` there too and put
  a txtar parser on `runtimepath` as `parser/txtar.so`
  (`tree-sitter build -o txtar.so` in a checkout of the grammar below).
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
pinned to the same commit in both. Every editor highlights the content of
`…/instructions` entries as Markdown (VS Code with its TextMate grammar,
the others with `injections.scm`); memo lsp's semantic tokens cover only
the lookups in them.

`editors/test MEMO` checks the Neovim, Helix and Zed setups against the
memo binary MEMO; CI runs it.
