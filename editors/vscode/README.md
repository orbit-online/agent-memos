# <img src="https://raw.githubusercontent.com/orbit-online/agent-memos/main/editors/vscode/icon.png" width="40" height="40" align="absmiddle" alt=""> agent-memos for VS Code

Language support for memo stores in the txtar encoding (`*.memo`), from
`memo lsp`: diagnostics for every problem and likely mistake, semantic
highlighting, completion of sections, keys, attribute names, values and
memo references, hover with documentation, memos and the answers of
lookups, go-to-definition for memo references, imports, attribute names,
values and lookups, references to attribute names, an outline, and
Markdown highlighting in instructions.

The extension runs `memo lsp` with the `memo` it brings, on Windows, macOS
and Linux on x64 and arm64. On other platforms it runs `memo` from PATH, so
`memo` has to be installed there
([Installing](https://github.com/orbit-online/agent-memos/blob/main/docs/install.md)).
The server loads the stores in memo's config file, so references and
definitions from other stores resolve, and checks open files as you type.

With the YAML extension (redhat.vscode-yaml), memo's config file is
checked against memo's JSON Schema as you edit it: `agent-memos/config.yaml` in
your config directory.

## Settings

- `agent-memos.path`: another `memo` binary, by name on PATH or as a path
  (default: the `memo` of the extension, else `memo` from PATH).
- `agent-memos.config`: memo's config file, whose stores the server loads
  (default: memo's own default). `~` is the home directory; a relative
  path is relative to the workspace.
- `agent-memos.args`: more arguments after `memo lsp`, such as `--store=PATH`.

## Building

```bash
npm ci
npm run package
```

This writes `agent-memos-VERSION.vsix`, which brings no `memo`; install it
with **Extensions: Install from VSIX...**.

`./package-targets BINS OUT` writes a package per platform with `memo`
inside, `agent-memos-TARGET-VERSION.vsix`, and the one without, to OUT.
BINS holds a `memo` per platform as `GOOS_GOARCH/memo` (`memo.exe` on
Windows), as in `linux_amd64/memo`. It needs `file` and `unzip`.
