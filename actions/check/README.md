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

`memo check` runs the injector programs of the stores it checks. On a
pull request, the action runs code from that pull request on the
runner. Give the job no secrets and a read-only token
(`permissions: contents: read`), and don't run it on
`pull_request_target`.

While this repository is private, another repository can use the
action only when Settings, Actions, General, Access allows it.
