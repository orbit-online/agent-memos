# memo check

A composite action that checks memo stores for problems, and lints
them, annotating each finding on its file and line. It builds `memo`
from its own checkout at the ref you use, so it needs no release.

```yaml
- uses: actions/checkout@v7
- uses: orbit-online/agent-memos/actions/check@main
  with:
    stores: |
      memos/**/*.memo
```

Inputs:

- `stores`: store files or globs (`**` included), one per line,
  relative to the workspace. A pattern that matches nothing fails.
- `config`: a memo config file whose stores to check, when `stores` is
  left out.
- `lint`: also report likely mistakes and fail on them (default
  `true`).

The step fails when `memo check` finds a problem, or, with `lint`,
when `memo lint` finds a likely mistake.

This repository is private: another repository can use the action only
when Settings, Actions, General, Access allows it.
