# Check stores in GitHub Actions

A change to the migration store can break a review rule for everyone
who loads it. The `orbit-online/agent-memos` action runs `memo check`
and, by default, `memo lint`. It annotates findings on the files in
GitHub and fails the step if either command finds anything.

## Check a team config on pull requests

Put the [team review config](sharing.md#review-a-team-change) at the root
of the repository as `team-check.yaml`, with `team/migrations.memo` and
`team/roster.memo` where that config expects them. Save the following as
`.github/workflows/memos.yaml`. For the example config offline,
get `doc=sharing/review-a-team-change`.

```yaml
name: Check memos
on: pull_request
permissions:
  contents: read

jobs:
  stores:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
        with:
          persist-credentials: false
      - uses: orbit-online/agent-memos@stable
        with:
          config: team-check.yaml
```

The `stable` branch follows releases. For reproducible checks, pin the
action to the commit you reviewed. The action sets up Go and builds the
command from the action's own source. It uses Bash, including on Windows.
Use forward slashes in the patterns you pass to Bash. Store programs
are off by default. Keep them off on pull requests from untrusted sources.

To see an annotation, try the [broken filter](troubleshooting.md#repair-a-broken-filter)
on a test branch. With `activity==reviewing` in the migration filter,
look for a `pragmas` error on that line. Change `==` back to `=`.
A clean run tells you the stores passed the checks. Keep the
[paired lookups](rules.md#check-what-changed) for verifying which
instructions a task actually gets.

## Require files to match a pattern

If a missing directory should fail the job, use `stores`. For example,
to require at least one store under `team`, put this step after checkout.
Include every store the files depend on. This example uses the standard
built-in vocabulary needed by the [team stores](sharing.md).

```yaml
- uses: orbit-online/agent-memos@main
  with:
    stores: |
      embed:base
      embed:agent
      embed:session
      embed:facets
      embed:usage
      embed:memos
      embed:conventions
      embed:docs
      team/**/*.memo
```

Each nonblank line names a built-in store, a path or a pattern.
Paths and patterns start at the workspace root.
Internal spaces are part of the path. Don't put shell quotes around a
pattern in the block. The action takes lines in order and sorts each
line's matches in the C locale. `**/` includes zero or more directory
levels. Recursive descent skips symlinked directories. Avoid overlapping
patterns that would load the same store twice.

| If you give the action | What happens when no file matches |
| --- | --- |
| A wildcard pattern in `stores` | The step fails with `No store matches`, even if other lines matched. |
| A glob inside the file named by `config` | The glob adds no stores. Other entries still load and the check can pass. |
| A literal path to a missing store | The checker reports a read problem. |

Use `config` for the same store selection and exclusions as a local
config. Its store paths resolve relative to the config file, and its
globs don't have the action's recursive `**/` behaviour. If `stores`
has any nonblank entries it takes precedence over `config`. Leaving
both out fails the step.

## Decide whether warnings should fail the job

The action runs lint even if the check reports a problem. A filter
with an invalid operator fails the check. A memo with no filter can
pass the check and still fail lint because it will never match.

To skip lint, add `lint: 'false'` alongside `config` or `stores` under
`with`. This removes the warnings from the run as well as from its
exit status. Both `lint` and `injectors` accept only `true` or `false`.

## Run injectors in a separate trusted job

Leave `injectors` off for untrusted changes. By default the action uses
`memo check --no-injectors`. It still checks static values. Lint never
runs the programs.

Setting `injectors: 'true'` executes code from the stores with the
job's environment. A pull request could change a script or the command
a store invokes. That code could read credentials, change the checkout
or write to `GITHUB_ENV` to affect later steps.

If you need to exercise an injector, use a separate job on a reviewed
revision, for example after merge to a protected branch. Use a fresh
runner, keep secrets out of the job and give it only read access to
the repository. Avoid passing files it produces to a privileged job.
Keep the pull-request checks separate.

For example, the following job belongs under `jobs` in a workflow
triggered on trusted pushes. It expects the [Unix detector](customise.md#detect-the-project-in-a-directory)
in `local-project.memo` at the repository root and that file listed
last in `team-check.yaml`.

```yaml
check-injector:
  runs-on: ubuntu-latest
  permissions:
    contents: read
  steps:
    - uses: actions/checkout@v7
      with:
        persist-credentials: false
    - uses: orbit-online/agent-memos@stable
      with:
        config: team-check.yaml
        injectors: 'true'
```

Choose the runner for the injector you want to exercise. A Unix-only
program won't run on Windows. The example detector reads `project.txt`
in the working directory. With no marker there, it can succeed without
supplying a project. To check the value locally, put a line containing
`roster` in `project.txt` at the root of your test checkout and run
`memo show injected --config=team-check.yaml` there once you trust the
stores. Look for `project=roster`.
