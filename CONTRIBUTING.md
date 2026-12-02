# Contributing

Issues and pull requests are welcome.

- The specification in `spec/` changes only on purpose. A fix to it, or a
  place where the implementation departs from it, starts as an issue.
- `nix develop` has every tool the checks need; the README, Development,
  lists them.
- After changing `docs/` or `spec/`, run `go generate ./...`: CI fails when
  `stores/docs.memo` or `lsp/docs_gen.go` is out of date.
- A commit subject starts with the area it changes, usually a package or a
  top-level directory (`spec:`, `docs:`, `store:`, `stores:`, `transport:`,
  `lsp:`, `ci:`), then a sentence: `lint: Skip the references of a memo that
  is absent itself`.
