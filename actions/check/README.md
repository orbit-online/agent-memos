# memo check

A composite action that checks memo stores for problems, and lints
them, annotating each finding on its file and line. It builds `memo`
from its own checkout at the ref you use, so it needs no release.

```yaml
- uses: actions/checkout@v7
- uses: orbit-online/agent-memos/actions/check@main
  with:
    stores: |
      embed:facets
      memos/**/*.memo
```

Inputs:

- `stores`: store files or globs (`**` included), one per line,
  relative to the workspace. A pattern that matches nothing fails.
  These are the only stores memo loads, so list the embedded stores
  yours rely on too, such as `embed:facets` for `topic` and `activity`.
- `config`: a memo config file whose stores to check, when `stores` is
  left out.
- `lint`: also report likely mistakes and fail on them (default
  `true`).

The step fails when `memo check` finds a problem, or, with `lint`,
when `memo lint` finds a likely mistake.

`memo check` runs the injector programs of the stores it checks, so on
a pull request it runs code from that pull request. Run it in a job of
its own on a GitHub-hosted runner, with no secrets and
`permissions: {contents: read}`, and not on `pull_request_target`. The
programs see the environment and the workspace of the step, and can
change later steps of the job through `GITHUB_ENV` and `GITHUB_PATH`.

While this repository is private, another repository can use the
action only when Settings, Actions, General, Access allows it.
