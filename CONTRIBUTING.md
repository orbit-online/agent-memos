# Contributing

Issues and pull requests are welcome. Open pull requests against `main`: the
default branch, `stable`, holds the latest release and only a release moves it.

- The specification in `spec/` changes only on purpose. A fix to it, or a
  place where the implementation departs from it, starts as an issue.
- After changing `docs/`, `spec/` or `plugin/bin/memo`, run
  `go generate ./...`: CI fails when `stores/docs.memo`,
  `internal/lsp/docs_gen.go` or `paseo/server/wrapper.ts` is out of date.
- A commit subject starts with the area it changes, usually a package or a
  top-level directory (`spec:`, `docs:`, `store:`, `stores:`, `transport:`,
  `lsp:`, `ci:`), then a sentence: `lint: Skip the references of a memo that
  is absent itself`.

## Checks

`nix develop` has every tool below.

```console
$ go test -race ./...         # Go tests, conformance suites included
$ go tool staticcheck ./...
$ go generate ./...           # the generated files, see above
$ models/check                # Alloy models of the spec
$ editors/test "$(which memo)" # Neovim, Helix and Zed setups
$ actionlint                  # the workflows
$ nix flake check             # the package and the docs site
```

## Layout

| Directory | What it holds |
|---|---|
| `cmd/memo` | The `memo` command |
| `internal/ql` | The query language |
| `internal/txtar` | The txtar encoding of store files |
| `internal/store` | The store model, merging, injectors and lint |
| `internal/output` | Answers of `memo get` and `memo list` |
| `internal/transport` | The service behind the CLI, MCP server and language server: config, store editing, MCP tools |
| `internal/lsp` | The language server |
| `internal` | Syntax trees and parsers, shared test helpers, `docgen` and `paseogen` |
| `conformance` | Test cases for the spec, in YAML |
| `models` | Alloy models of the spec |

`spec/base.memo` is `embed:base`, and `stores/` holds the other embedded
stores. `editors/`, `mcpb/` and `nix/` hold the editor setups, the Claude
Desktop bundle and the Nix package. `action.yml` is the GitHub action, and
`testdata/action` holds the fixtures of the test job of the action.

## Forks

To rename a fork, replace `orbit-online/agent-memos` in every file with the fork's
owner and name, and run `go generate ./...`. The links in the generated docs
follow the module path in `go.mod`.

## Releases

A tag `vX.Y.Z` starts `.github/workflows/release.yaml`. The tag has to be
signed with an SSH key that `.github/allowed_signers` lists under the
principal `releaser` (`git tag -s`, with `gpg.format` set to `ssh`), and
GitHub has to report the signature as verified, which needs the key added
as a signing key to the GitHub account of the tagger. Without both, the
release stops before anything is built. To check a tag before pushing it:

```console
$ git -c gpg.ssh.allowedSignersFile=.github/allowed_signers tag -v vX.Y.Z
```

After the tests pass and the tag passes these checks, the workflow packages
the VS Code extension and runs GoReleaser, which builds `memo` for Linux,
macOS and Windows on amd64 and arm64 and uploads the archives, `memo.mcpb`,
the extension, `config.schema.json` and `checksums.txt` to a GitHub release,
with notes of the commits since the previous tag, grouped by the area before
the colon of their subjects. The notes leave out the areas of housekeeping
that `.goreleaser.yaml` lists, such as `release` and `build(deps)`. The job
then attests the build provenance of every file that `checksums.txt` lists,
which `gh attestation verify` checks. Last, a job points the branch `stable`
at the release, in a commit that adds `nix/version` and the pin of the plugin:
`plugin/version` and the `checksums.txt` of the release. The same commit
writes the version into the manifests of the plugin (`plugin.json`,
`plugin/plugin.json` and `plugin/.claude-plugin/plugin.json`), and the version
and `checksums.txt` into `paseo/server/pin.ts` for the Paseo plugin, which
writes them out beside its copy of the wrapper, and the tag into the `uses:`
line of the GitHub action in `docs/action.md` and `stores/docs.memo`, which
show `@main` on `main`. The release build writes the same tag into its copy
of `stores/docs.memo` before it compiles, so the docs a released `memo`
answers with name that release. The marketplace files install
the plugin from `stable`, and Paseo installs the default branch, which is
`stable`. So `main` carries no pin, and `plugin/test` tests the wrapper with a
fake release from a directory. It also checks that every marketplace file and
manifest parses and that each path one of them names exists.

Beside the job that moves `stable`, a job publishes the extension of the
release, `orbit-online.agent-memos`, to the VS Code Marketplace (`vsce publish
--oidc`) and to Open VSX (`ovsx publish --trusted-publishing`). It stores no
token: each marketplace trusts the workflow file `release.yaml` of
`orbit-online/agent-memos` through a trusted publisher, set up under the
publisher `orbit-online` on the Marketplace and under the namespace
`orbit-online` on Open VSX. Neither names a branch or tag; the job runs only
after the release job has checked the tag. The job publishes the
`.vsix` attached to the release, and skips a marketplace that has the version
already, so a failed upload can be run again on its own. A failure there
leaves the GitHub release and `stable` as they are.

The Open VSX step runs only while the repository variable `OPEN_VSX_TRUSTED`
is `true`. Open VSX registers a trusted publisher only for the owner of the
namespace and for an extension that has a version, so until the claim of the
namespace is approved the variable stays unset, and the `.vsix` of each
release goes up by hand: `npx ovsx publish agent-memos-VERSION.vsix`, with an
access token of Open VSX.
