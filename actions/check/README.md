# memo check

A composite action that checks memo stores for problems, and lints
them, annotating each finding on its file and line. It builds `memo`
from its own checkout at the ref you use, so it needs no release.

```yaml
- uses: actions/checkout@v7
- uses: orbit-online/agent-memos/actions/check@main
  with:
    stores: |
      embed:base
      embed:agent
      embed:session
      embed:facets
      memos/**/*.memo
```

Inputs:

- `stores`: store files or globs (`**` included), one per line,
  relative to the workspace. A pattern that matches nothing fails.
  These are the only stores memo loads, so list the embedded stores
  yours rely on too.
- `config`: a memo config file whose stores to check, when `stores` is
  left out.
- `lint`: `true` or `false`: also report likely mistakes and fail on them
  (default `true`).
- `injectors`: `true` or `false`: run the injector programs of the stores
  (default `false`).

The step fails when `memo check` finds a problem, or, with `lint`,
when `memo lint` finds a likely mistake.

The injector programs of the stores are code, and on a pull request they
are code from that pull request. The action runs none of them unless
`injectors` is `true`. Without them it leaves out the problems that only
a program shows: one that fails, and a value it gives that is malformed
or doesn't fit its type.

With `injectors: true`, run the action in a job of its own on a
GitHub-hosted runner, with no secrets and
`permissions: {contents: read}`, and not on `pull_request_target`. The
programs see the environment and the workspace of the step, and can
change later steps of the job through `GITHUB_ENV` and `GITHUB_PATH`.
