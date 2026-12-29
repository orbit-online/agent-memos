# Contributing

Issues and pull requests are welcome. Open pull requests against `main`: the
default branch, `stable`, holds the latest release and only a release moves it.

- The specification in `spec/` changes only on purpose. A fix to it, or a
  place where the implementation departs from it, starts as an issue.
- After changing `docs/` or `spec/`, run `go generate ./...`: CI fails when
  `stores/docs.memo` or `internal/lsp/docs_gen.go` is out of date.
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
$ (cd editors/vscode && npm ci && MEMO_BIN="$(which memo)" node test/run.js) # VS Code
$ plugin/test                 # the front of the plugin, the manifests and the opencode plugin (node)
$ (cd paseo && npm ci && npm run typecheck && npm test) # the Paseo plugin
$ launcher/build.sh TARGET OUT # a launcher as the release builds it
$ launcher/test LAUNCHER      # a launcher built for this system
$ actionlint                  # the workflows
$ nix flake check             # the package with its Go tests, and the docs site
```

`launcher/build.sh` holds the recipe of a launcher, flags included; on
Linux it needs `zig` and `cargo-zigbuild`, which the workflows take from the
root `flake.lock`. Those two and the toolchains of the macOS and Windows
runner images can change the bytes too, but a release builds the launchers
again only for a change under `launcher/`. The Test workflow builds, tests
and starts the launchers only when a push changes `launcher/`, `plugin/`,
`.github/workflows/test.yaml` or `.github/launchers.sh`, which decides this,
and skips those jobs otherwise.

`test/run.js` of the VS Code extension runs its tests in a stable VS Code
that it downloads, or in the Electron binary of a VS Code for Linux that
`CODE` names. With `VSIX=PACKAGE` in place of `MEMO_BIN`, it installs the
package and tests it with a `memo` on `PATH` that fails, so only the `memo`
inside the package passes. The Test workflow builds all seven packages on
Linux, checks the `memo` in each and tests the one for Linux on x64; on
Windows and macOS, on x64 and arm64 each, it builds the package of that
platform and tests it the same way.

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
| `internal` | Syntax trees and parsers, shared test helpers, `docgen` |
| `conformance` | Test cases for the spec, in YAML |
| `models` | Alloy models of the spec |

`spec/base.memo` is `embed:base`, and `stores/` holds the other embedded
stores. `editors/`, `mcpb/` and `nix/` hold the editor setups, the Claude
Desktop bundle and the Nix package. `plugin/` is the plugin for the agents,
`launcher/` the launcher it starts `memo` with, and `paseo/` the plugin for
Paseo. `action.yml` is the GitHub action, and
`testdata/action` holds the fixtures of the test job of the action.

After editing `nix/docs/theme/mark.svg`, run `bash nix/docs/icons.sh`
with `rsvg-convert` on your path to refresh the package and MCP server icons.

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

After the tests pass and the tag passes these checks, the workflow runs
GoReleaser, which builds `memo` for Linux, macOS and Windows on amd64 and
arm64 and uploads the archives, `memo.mcpb`, `config.schema.json` and
`checksums.txt` to a GitHub release,
with notes of the commits since the previous tag, grouped by the area before
the colon of their subjects. The notes leave out the areas of housekeeping
that `.goreleaser.yaml` lists, such as `release` and `build(deps)`. The job
then attests the build provenance of every file that `checksums.txt` lists,
which `gh attestation verify` checks. Last, a job points the branch `stable`
at the release, in a commit that adds `nix/version` and the launchers of the
plugin: `plugin/bin/memo.linux-x86_64`, `memo.linux-aarch64`,
`memo.macos-x86_64`, `memo.macos-aarch64` and `memo.exe`, which serves
Windows on Arm too. The tests of the same run build them, unless `launcher/`
has the same tree at the tag as on `stable` and `stable` holds all five;
then the release takes the five from `stable` unchanged, and only a change
under `launcher/` builds them again. Either way the tests start `memo`
through the launchers that ship, on Linux, macOS and Windows on amd64 and
arm64. Beside them goes
`plugin/bin/memo.manifest.json`, which `launcher/manifest.sh` writes from
the `checksums.txt` of the release and which fails unless that lists the
archives of all six platforms. The same commit writes the version into the
manifests of the plugin (`plugin.json`, `plugin/plugin.json` and
`plugin/.claude-plugin/plugin.json`), and the version and `checksums.txt` into
`paseo/server/pin.ts` for the Paseo plugin, and the tag into the `uses:`
line of the GitHub action in `docs/action.md` and `stores/docs.memo`, which
show `@main` on `main`. The release build writes the same tag into the copy of
`stores/docs.memo` that it compiles, so the docs a released `memo` answers
with name that release. The marketplace files install the plugin from
`stable`, and Paseo installs the default branch, which is `stable`. So `main`
carries no launcher and no pin, and the tests of the Paseo plugin serve it a
fake release from a local server. `plugin/test` checks that every
marketplace file and manifest parses and that each path one of them names
exists, and that the opencode plugin registers `bin/memo` by its absolute
path. GoReleaser packs `memo.mcpb` with `mcpb/pack.py`, which names the
files and the command of each operating system. The tests pack it from a
snapshot build, check it with `mcpb/test` and start it on Linux, macOS and
Windows on amd64 and arm64 with `mcpb/start.js`.

Beside the job that moves `stable`, three jobs attach the extension
`orbit-online.agent-memos` to the release and publish it to the VS Code
Marketplace (`vsce publish --oidc`) and to Open VSX (`ovsx publish
--trusted-publishing`). They store no token: each marketplace trusts the workflow file `release.yaml` of
`orbit-online/agent-memos` through a trusted publisher, set up under the
publisher `orbit-online` on the Marketplace and under the namespace
`orbit-online` on Open VSX. Both name the GitHub environment `marketplace`
besides the workflow file, and only the job `extension-publish` declares it:
a token from another job of the workflow carries no environment, and both
marketplaces refuse it. Neither names a branch or tag; the jobs run only
after the release job has checked the tag. The job `extension` takes `memo`
from the archives of the release, each checked against `checksums.txt`, and
`editors/vscode/package-targets` packages the extension once for each of the
six platforms with that `memo` inside, and once without a target and
without `memo`, the package for every other platform. It attests the build
provenance of the seven packages, like the files in `checksums.txt`. The job
`extension-assets`, the only one of the three that may write to the
release, attaches them, and `extension-publish` publishes the same seven
files to both marketplaces. Each of the three can be run again on its own:
`extension` then takes a package that the release has already, after `gh
attestation verify` has checked it, in place of the one it built, so the
release and the marketplaces carry the same bytes; `extension-assets`
attaches only the packages that the release lacks and fails on one that the
release has with other bytes; `extension-publish` skips each package that a
marketplace has already. A failure there leaves the archives of the release
and `stable` as they are.

Two more jobs list `memo.mcpb` of the release in the
[MCP Registry](https://registry.modelcontextprotocol.io) as
`io.github.orbit-online/agent-memos`. The job `registry` checks the bundle
against `checksums.txt`, and `mcpb/server-json` writes `server.json` with the
version of the tag, the download URL and SHA-256 of the bundle, and the title
and description of `mcpb/manifest.json`. The job also gets `mcp-publisher`,
at the version that `.github/mcp-publisher/go.mod` on `main` requires, and
checks it with `cosign` against the release workflow of
`modelcontextprotocol/registry`. Dependabot bumps that version, since the
registry stops accepting old versions of `mcp-publisher`. The job
`registry-publish` logs in with the OIDC token of GitHub Actions, which the
registry trusts for the namespace `io.github.orbit-online`, and publishes
with `--skip-existing`. A rerun then skips a version that the registry has
with the same `server.json` and fails on one with another, since the registry
never changes a published version. The test job `registry` writes
`server.json` for a snapshot bundle and a made-up tag, compares it with the
manifest in the bundle, and has the registry validate it.

## Documentation site

Run `nix run .#mkdocs -- serve` to preview one checkout. Restart after
edits so Nix regenerates the sources and theme. `nix build .#docs`
builds the site with strict link checks.

The Pages workflow publishes one site. The root follows `stable` and
`/main/` follows development. Both use the theme and homepage label from `main`.
Each has its own content, navigation and search index. A release calls the
workflow after updating `stable` because a push made with `GITHUB_TOKEN`
doesn't trigger another push workflow.

In the repository's Pages settings, select **GitHub Actions** as the
source. Deployment rules for the `github-pages` environment need to
allow the `main` and `stable` branches and release tags matching `v*`.
The first push to `main` with this workflow can publish both editions.
The **Run workflow** button becomes available under **Documentation**
in Actions once the workflow reaches the default branch, `stable`.

To test the combined build locally, use a scratch directory with
checkouts named `stable` and `main` side by side. From their parent,
run `bash main/nix/docs/pages.sh` with Nix and jq available. The build
replaces `site/` and writes temporary MkDocs configs in that directory's
parent. Serve the result with `python3 -m http.server --directory site`.
