# Configuration

`memo --help` shows the default config path. Use `--config=PATH` to
select another file. The user controls which stores load. Review a
store before adding it, including any programs it can run. A glob
also trusts future matches.

| System | Default file |
| --- | --- |
| Linux and macOS | `$XDG_CONFIG_HOME/agent-memos/config.yaml`, normally `~/.config/agent-memos/config.yaml` |
| Windows | `%AppData%\agent-memos\config.yaml` |

Use an absolute `XDG_CONFIG_HOME`. If the default file is missing or
there's no default config directory, `memo` uses the [built-in stores](stores.md)
plus `embed:setup`. A missing file named by `--config` is an error.
An **existing empty file loads no stores**.

The MCP server reads the config again on each tool call. Its offer of
setup is chosen at launch. For a generated config, change the
[Home Manager settings](install.md#home-manager).

## Keys

Put the settings in the first YAML document. The only top-level keys
are `$schema` and `stores`. Write each at most once. Use strings for
paths and quote patterns, especially ones starting with `*`.

This example keeps the usual built-ins and adds
[the migration store](first-memo.md#give-the-reminder-a-filter)
from the same directory.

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
  - migrations.memo
```

## `$schema`

<!-- generated: schema /properties/$schema -->

This optional string lets an editor validate the YAML. Use the
[release schema](https://github.com/orbit-online/agent-memos/releases/latest/download/config.schema.json)
or a local copy. `memo` doesn't fetch it.

## `stores`

<!-- generated: schema /properties/stores -->

Give the complete list. Omitting `stores` or writing `stores: []`
selects nothing. The reader also treats YAML null as empty. A single
CLI `--store` bypasses the list and its exclusions. Repeat that flag
in the order you want.

Order matters when two stores type the same name. The last supplies
its type and **all** its automatic values, even if it supplies none.
For example, load a store that sets `project=roster` after one that
only declares `project=string`. Writing a description alone doesn't
claim a name.

The last description wins separately for each name and value.
Changing a type discards earlier descriptions for that name and its
values. Conflicting types or descriptions are reported. Two stores
with the same internal name also cause a report, and the later store
replaces the earlier one. Identical memo slugs in different stores
are independent.

## Built-in entries

<!-- generated: schema /properties/stores/items/anyOf/0 -->

Use an identifier such as `embed:facets` directly in the list. Keep
the [built-ins](stores.md) together unless you've checked their
imports. For an editable copy, [replace the original entry](customise.md#change-a-built-in-instruction).

## File entries

<!-- generated: schema /properties/stores/items/anyOf/1 -->

Use an absolute path, a path relative to the config directory or
`~/` for the user's home directory. For example, `- 'team/*.memo'`
expands in place to the matching files in filename order under
`team` beside the config. A relative `--store` argument instead
starts in the working directory and names a single file.

File patterns support `*`, `?` and bracket classes within a path
component. `**` doesn't search recursively. On Windows use `/` in
patterns to avoid ambiguity with path separators. A valid glob with
no matches contributes nothing. A missing literal file is reported.
Avoid listing a file both directly and through a glob.

## Exclusions

<!-- generated: schema /properties/stores/items/anyOf/2 -->

Replace a plain list item with a mapping. `store` is required and
accepts an embedded identifier, a file or a glob. Optional `exclude`
lists exact slugs or slug patterns for each selected store.

```yaml
stores:
  - store: 'team/*.memo'
    exclude: [review-rollback, 'draft-*']
  - personal.memo
```

This example loads just the team files and `personal.memo`. It hides
matching team memos from lookups and suppresses findings inside them
in `check` and `lint`. Unmatched patterns are harmless. Inspect the
actual matches with [`memo show excluded`](cli.md#memo-show-excluded).

Even `exclude: ['*']` leaves the store's types, documentation and
injectors active. Exclusion doesn't prevent edits through MCP. Remove
the store from the selection to stop loading it.
