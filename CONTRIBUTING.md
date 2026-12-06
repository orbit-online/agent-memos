# Contributing

Issues and pull requests are welcome.

- The specification in `spec/` changes only on purpose. A fix to it, or a
  place where the implementation departs from it, starts as an issue.
- After changing `docs/` or `spec/`, run `go generate ./...`: CI fails when
  `stores/docs.memo` or `lsp/docs_gen.go` is out of date.
- A commit subject starts with the area it changes, usually a package or a
  top-level directory (`spec:`, `docs:`, `store:`, `stores:`, `transport:`,
  `lsp:`, `ci:`), then a sentence: `lint: Skip the references of a memo that
  is absent itself`.

## Checks

`nix develop` has every tool below.

```console
$ go test -race ./...         # Go tests, conformance suites included
$ go tool staticcheck ./...
$ go generate ./...           # stores/docs.memo from docs/ and spec/
$ models/check                # Alloy models of the spec
$ editors/test "$(which memo)" # Neovim, Helix and Zed setups
$ nix flake check             # the package and the docs site
```

## Layout

| Directory | What it holds |
|---|---|
| `cmd/memo` | The `memo` command |
| `ql` | The query language |
| `txtar` | The txtar encoding of store files |
| `store` | The store model, merging, injectors and lint |
| `output` | Answers of `memo get` and `memo list` |
| `transport` | The service behind the CLI, MCP server and language server: config, store editing, MCP tools |
| `lsp` | The language server |
| `internal` | Syntax trees and parsers, shared test helpers, and `docgen` |
| `conformance` | Test cases for the spec, in YAML |
| `models` | Alloy models of the spec |

`spec/base.memo` is `embed:base`, and `stores/` holds the other embedded
stores. `editors/`, `actions/check`, `mcpb/` and `nix/` hold the editor
setups, the GitHub action, the Claude Desktop bundle and the Nix package.

## Releases

A tag `vX.Y.Z` starts `.github/workflows/release.yaml`. After the tests pass,
it packages the VS Code extension and runs GoReleaser, which builds `memo` for
Linux, macOS and Windows on amd64 and arm64 and uploads the archives,
`memo.mcpb`, the extension, `config.schema.json` and `checksums.txt` to a
GitHub release, with a changelog of the commits since the previous tag. Every
Monday, `.github/workflows/auto-release.yaml` tags the next patch version and
starts the release for it, when anything has landed since the last tag.
