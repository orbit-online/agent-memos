# Config

The config file lists the stores that every `memo` call loads, in store order.
It is YAML.

```yaml
$schema: https://github.com/orbit-online/agent-memos/releases/latest/download/config.schema.json
stores:
  - embed:base
  - embed:agent
  - embed:session
  - embed:facets
  - embed:usage
  - embed:memos
  - embed:conventions
  - embed:docs
  - go.memo
```

## Location

`memo` reads `config.yaml` in the `agent-memos` directory of the user config
directory:

| OS | Path |
|---|---|
| Linux | `$XDG_CONFIG_HOME/agent-memos/config.yaml`, by default `~/.config/agent-memos/config.yaml` |
| macOS | `~/Library/Application Support/agent-memos/config.yaml` |
| Windows | `%AppData%\agent-memos\config.yaml` |

`memo --help` prints the path on the current machine. The option
`--config=PATH` names another config file, which has to exist.

```console
$ memo check --config=/home/u/src/team/config.yaml
```

## Built-in default

Without a file at the default path, `memo` loads the eight
[embedded stores](stores.md) in this order: `embed:base`, `embed:agent`,
`embed:session`, `embed:facets`, `embed:usage`, `embed:memos`,
`embed:conventions`, `embed:docs`, and then
[`embed:setup`](stores.md#embedsetup), which informs the agent that there is no
config yet. A config file replaces this list, so list the embedded stores you
want to keep.

## Keys

### `$schema`

<!-- generated: schema /properties/$schema -->

VS Code with the YAML extension checks the file against this schema
([VS Code](editors.md#vs-code)).

```yaml
$schema: https://github.com/orbit-online/agent-memos/releases/latest/download/config.schema.json
```

### `stores`

<!-- generated: schema /properties/stores -->

Each entry is an embedded store or a store file:

```yaml
stores:
  - embed:base
  - go.memo
```

#### Embedded stores

<!-- generated: schema /properties/stores/items/anyOf/0 -->

```yaml
stores:
  - embed:facets
```

#### Store files

<!-- generated: schema /properties/stores/items/anyOf/1 -->

```yaml
stores:
  - go.memo              # next to config.yaml
  - ~/src/team/team.memo # in the home directory
  - stores/*.memo        # every match, in file name order
```

A glob that matches nothing adds no store. A file that doesn't exist is the
problem [`read`](problems.md#read).

#### Excluding memos

<!-- generated: schema /properties/stores/items/anyOf/2 -->

```yaml
stores:
  - embed:base
  - store: embed:memos
    exclude:
      - writing-general  # one memo, by its slug
      - writing-filter-* # every memo whose slug matches
  - store: stores/*.memo # in every store the glob matches
    exclude: [drafts]
```

No answer and no [`memo list`](cli.md#memo-list) has an excluded memo, and a
`before` or `after` pragma that refers to it resolves to nothing, as if the
store didn't have the memo. [`memo check`](cli.md#memo-check) and
[`memo lint`](cli.md#memo-lint) judge the store with the memo and report
nothing that lies in it. Documentation and attribute names that only the memo
uses count as used, and `memo lint` doesn't report a `before` or `after` pragma
that refers to the memo as the case `dangling-reference`. The problem
[`cycle`](problems.md#cycle) is judged without the memo, as an answer orders
memos. A filter of the memo that doesn't parse uses no attribute name. A slug
that matches no memo excludes nothing. A file that isn't valid UTF-8 is still
omitted as a whole, with its problem, when the invalid bytes are in an excluded
memo.

Of the tools of [`memo mcp`](mcp.md), `show` reports the problems of an
excluded memo, and `write_memo`, `delete_memo` and `set_store` refuse an edit
that adds one, as for any memo. The language server ([Editors](editors.md))
gives no diagnostics in an excluded memo.
[`memo show excluded`](cli.md#memo-show) prints the memos the config excludes.

Exclude a memo from a store you load but don't maintain, when you don't want
the memo or its problems aren't yours to fix.

## Store order

Store order is the order of the `stores` list. An answer prints memos in store
order where scopes and pragmas leave them unordered ([Order](../spec/memo.md#order)).
When several stores type an attribute name, the last of them in store order sets
its type and its injected attributes. When several stores document a name or a value,
the last of them sets its documentation, unless a later store types the name
differently ([Merging stores](../spec/memo.md#merging-stores)). A store that types a
name differently from the previous store that types it is the problem
[`retyped`](problems.md#retyped), and documentation that differs from the
documentation it replaces is the problem [`redocumented`](problems.md#redocumented).

## `--store`

The option `--store=PATH`, given once or more, replaces the whole `stores` list
for one call. It takes a store file or `embed:NAME`. A relative path is relative
to the working directory. `memo` expands neither `~` nor globs in it, and
excludes no memo ([Excluding memos](#excluding-memos)):

```console
$ memo check --store=embed:facets --store="$HOME/.config/agent-memos/go.memo"
```

## Problems with the config

A config file that `memo` can't read or parse, that has an unknown key, an
entry without a store or a malformed glob, of stores or of slugs, or that has an entry `~` or one starting with `~/` while there
is no home directory, is the problem [`config`](problems.md#config). `memo` then
loads no store.
