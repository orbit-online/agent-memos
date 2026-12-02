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
[`embed:setup`](stores.md#embedsetup), which tells the agent that there is no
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

#### Disabling memos

<!-- generated: schema /properties/stores/items/anyOf/2 -->

```yaml
stores:
  - embed:base
  - store: embed:memos
    disable:
      - writing-general  # one memo, by its slug
      - writing-filter-* # every memo whose slug matches
  - store: stores/*.memo # in every store the glob matches
    disable: [drafts]
```

A disabled memo is [absent](../spec/memo.md#absent-memos), as if the store gave it
`state=disabled`: no answer has it, and a `before` or `after` pragma that refers
to it resolves to nothing. It is still checked for problems. [`memo lint`](cli.md#memo-lint)
doesn't report a `before` or `after` pragma that refers to a disabled memo, or
that a disabled memo has, as the case `dangling-reference`. A slug that
matches no memo disables nothing. [`memo show disabled`](cli.md#memo-show)
prints the memos the config disables.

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
disables no memo ([Disabling memos](#disabling-memos)):

```console
$ memo check --store=embed:facets --store="$HOME/.config/agent-memos/go.memo"
```

## Problems with the config

A config file that `memo` can't read or parse, that has an unknown key, an
entry without a store or a malformed glob, of stores or of slugs, or that has an entry `~` or one starting with `~/` while there
is no home directory, is the problem [`config`](problems.md#config). `memo` then
loads no store.
