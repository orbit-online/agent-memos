# memo for VS Code

Language support for memo stores in the txtar encoding (`*.memo`), from
`memo lsp`: diagnostics for every problem and likely mistake, semantic
highlighting, completion of sections, keys, attribute names, values and
memo references, hover with definitions and the answers of lookups, and
go-to-definition for `before`/`after` and imports.

The extension runs `memo lsp`, so `memo` has to be installed. The server
loads the stores in memo's config file, so references and definitions
from other stores resolve, and checks open files as you type.

## Settings

- `memo.path`: the `memo` binary (default `memo`, from PATH).
- `memo.args`: arguments after `memo lsp`, such as `--config=PATH`.

## Building

```bash
npm ci
npm run package
```

This writes `memo-VERSION.vsix`; install it with **Extensions: Install
from VSIX...**.
