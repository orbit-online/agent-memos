# MCP tools

Start `memo mcp` over stdio. Use `tools/list` for the tool schemas.
The examples under each tool give the `arguments` object to put in
a `tools/call` request. For example, a complete request on an
initialized connection is one line.

```json
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list","arguments":{"name":"activity"}}}
```

Check for a JSON-RPC `error`, then check `result.isError` for a
tool failure. On success, `get`, `list` and `dump` return text in
`result.content[0].text`. The other tools return objects in
`result.structuredContent`. Findings and lookup reports can arrive in
successful results.

Load trusted stores only. `get`, `list`, `check` and `injected` can
execute their programs. A client that only needs lookups can expose
just `get` and `list` to its agent. The editing tools operate with the
server process's file permissions. Even with `--store`, `create_store`
can create a file in another writable directory. Let the user decide
what to save. Only the user changes the config.

## Connection and encoding

Run `memo mcp [--config=PATH] [--store=PATH]...`. Send one UTF-8
JSON-RPC message per line on stdin and read replies on stdout.
Match replies by ID. The server ignores blank lines. It reports a
parse error (`-32700`) for malformed JSON and an invalid request
(`-32600`) for a batch or a line over the MCP SDK's input limit.
Send the corrected message separately. A bad line doesn't end the
session.

The default config or `--config` file is read again for each tool
call. One or more `--store` options replace that selection with a
fixed list in argument order. The server rereads the stores themselves.
An edit or a config change can affect the next lookup.

The server chooses its instructions at startup. With no default config
it offers help setting up. With a config or explicit stores it suggests
the startup lookup if needed. Restart to refresh this offer. The client
decides whether the agent sees it.

MCP carries only valid UTF-8. When a lookup can't send a block including
its scope, or the name or value on a listing line, it drops the whole
block or line. If only the documentation fails, the line survives
without it. Look for `BROKEN: transport:`. Invalid bytes in report text
become `U+FFFD` before sorting. The CLI can emit the original bytes.

See [Connect a custom client](client.md#call-get-through-mcp) for
initialization and a working exchange.

## Request metadata

Injectors run by `get`, `list`, `check` and `injected` see
`MEMO_TRANSPORT=mcp`. The server supplies `MEMO_MCP_META` as JSON
according to the protocol version declared in the **call's**
`params._meta` (the Go SDK's `mcp.MetaKeyProtocolVersion`). The version
requested at initialization doesn't decide this. Keep `_meta` alongside
`arguments`, outside the tool input.

| Version on this call | What reaches the injector |
| --- | --- |
| Missing or earlier than `2026-07-28` | Only `clientInfo` from `initialize` under `io.modelcontextprotocol/clientInfo`. Without that information the variable is unset. |
| `2026-07-28` or later | The complete `_meta` object for this call, including client-supplied fields. |

For example, an older client that identified itself as
`{"name":"review","version":"1"}` supplies the following object even
if the call also sent custom metadata.

```json
{"io.modelcontextprotocol/clientInfo":{"name":"review","version":"1"}}
```

The limit is **32,752 bytes** after JSON encoding. Above it the
injectors still run, with the variable unset. The call reports
`mcp-meta`. Reduce the metadata and retry. Keep secrets out of
metadata passed to store programs.

## get

Call `get` with one required string, `notification`, containing all the
facts for this lookup. Use `{"notification":""}` for injected facts alone.
Omitting the field is an invalid call. Only use stores whose injectors
you trust.

```json
{"notification":"topic=migrations activity=reviewing"}
```

With `memo mcp --store=migrations.memo` and the
[first migration store](first-memo.md#give-the-reminder-a-filter),
`content[0].text` contains the following.

```text
OK

SCOPE: topic=migrations activity=reviewing
Identify any data the rollback would fail to restore.
```

Repeat a name for multiple values. An explicit `NAME=` replaces all
injected values of that name even if the attribute is malformed. Use
concrete values, escaping once for the notification and again for JSON.
For example, `{"notification":"topic=release\\ notes"}` supplies one
value containing a space.

`OK` alone means no match. Read any reports in its place before using
the remaining text. `{"notification":"topic=migrations activity==reviewing"}`
gives `MALFORMED: syntax: activity==reviewing`. The server drops that
attribute and still evaluates `topic=migrations`. Resend both facts
with a single `=` as above. `BROKEN:` identifies a setup or transport
problem. Those lines follow any `MALFORMED:` lines in the header.
If an instruction block or its scope contains invalid UTF-8, MCP
omits the whole block and reports `BROKEN: transport:`.

Keep the instructions in answer order. Each `SCOPE:` governs the
blocks up to the next scope. `general` applies throughout the work.

## list

Call `list` to discover the vocabulary that the current stores' filters
use. This lookup runs injectors. Only filters compatible with the
injected facts contribute to the list.

| Arguments | Result in `content[0].text` |
| --- | --- |
| `{}` or `{"name":""}` | Names the caller can supply, omitting injected names. |
| `{"name":"activity"}` | The name and its listed values, in first mention order. |

Pass one bare name. `{"name":"activity=reviewing"}` is a tool error.
An unfamiliar name gets a line of its own unless it was dropped due
to an unknown type. With just the [first migration store](first-memo.md#give-the-reminder-a-filter),
`{"name":"activity"}` returns this text.

```text
OK

activity
activity=reviewing # Examining a proposed change for problems
```

A `BROKEN:` header in place of `OK` can mean an incomplete listing.
For invalid UTF-8 in a name or value, MCP drops the entire line.
If only the documentation contains invalid UTF-8, MCP drops just
the documentation. Both cases produce `BROKEN: transport:`.

Copy the part before ` # `, retaining escapes and encoding backslashes
for JSON. For `[matching=glob]` choose a concrete matching value.
A name defaults to `string` unless marked `[type=...]`. Drop one
leading `\` from documentation after the tags.

A filter such as `activity!=reviewing` also lists `activity=reviewing`.
Use `get` with the full set of facts to see what actually applies.

## check

Use `check` to find problems in the loaded stores and their injected
values. Use trusted stores only. **Injectors from other stores can
run even if you ask for just one store's findings.**

```json
{"store":"example/migrations"}
```

`store` accepts a unique store name or its exact path as loaded.
Use the path for ambiguous names. An unknown store is a tool error.
`{}` or `{"store":""}` gives all findings, including problems with the
config itself. A store selector filters the report after checking.
Exclusions suppress problems inside the excluded memos.

`structuredContent` contains `{"findings":[]}` on a clean check.
Otherwise each string in `findings` is one `error: NAME: DETAIL` line.
Fix the cause and repeat the call. For a check without running
programs use [`memo check --no-injectors`](cli.md#memo-check)
from the shell.

## lint

`lint` finds likely mistakes without running injectors. For instance, a memo
can have instructions and pass `check` yet never match because it
has no filter.

```json
{"store":"example/migrations"}
```

`store` limits the findings to one loaded store by unique name or
exact path as loaded. Use the path for ambiguous names. An unknown
store is a tool error. `{}` or `{"store":""}` reports across stores.
Other loaded stores still supply context such as documentation.
Findings inside excluded memos stay out of the report.

Read `structuredContent.findings` for `warning: NAME: DETAIL` strings.
`{"findings":[]}` means there were no warnings. Run `check` too.
A store with a loading error may have no warnings.

## injected

Call `injected` with `{}` to see which facts the server adds in its own
environment. This runs the stores' injector programs. Use trusted
stores only. There is no store selector.

With `memo mcp --store=migrations.memo` and the
[first migration store](first-memo.md#give-the-reminder-a-filter),
`structuredContent` is exactly

```json
{"attributes":[],"problems":[]}
```

Each `attributes` item is a raw `NAME=VALUE` string. Split at the
first `=` and preserve literal spaces. `problems` holds one
`error: NAME: DETAIL` string per problem. Valid attributes can still
be present.

With `embed:base` loaded, expect a date but no working directory
from that store. The same store supplies `path` on the CLI. For a
project lookup over MCP, pass the relevant absolute path to `get`.

## dump

Use `dump` to read a complete embedded store as shipped, even if it
isn't loaded.

```json
{"store":"embed:facets"}
```

`store` is required. Use `embed:` followed by `base`, `agent`,
`session`, `facets`, `usage`, `memos`, `conventions`, `docs` or `setup`.
Other names and file paths are tool errors. The result is the store
text in `content[0].text`. No program runs and no file is written.

To customise it, save the text to a new file with the user's agreement.
The user can replace the embedded entry in their config with that
file. Loading both copies can cause a duplicate store name.

## show

Use `show` to read a loaded store or one memo before editing. `store` is required.
Use the exact path as loaded, `embed:NAME` for a loaded built-in or a
unique store name. An exact path wins. Use the path if a name is
ambiguous. No injector runs.

```json
{"store":"example/migrations"}
```

Omit `memo` or pass `""` for the store view. In `structuredContent`,
`memos` lists the slugs in file order by `instructions` entry, with
slugs lacking instructions last. In the [migration example](first-memo.md#give-the-reminder-a-filter)
it's `["review-rollback"]`. The editable sections are `properties`,
`imports`, `types`, `docs` and `static`. `locked` lists the dynamic
value and program entries that edits can't change.

```json
{"store":"example/migrations","memo":"review-rollback"}
```

With a slug you get `memo`, `pragmas`, `annotations` and `instructions`
for that memo instead. An unknown slug is a tool error. Empty optional
fields can be absent in either view. Items are ordered `key` and `value`
pairs, except for `docs` items with `subject` and optional `text`.
Comments and unreadable lines don't appear. For repeated sections the
last occurrence supplies the items.

Both views include `store` (the loaded path) and `hash` (lowercase
hex SHA-256 of the entire file). Look for `name`, `embedded: true` for
read-only built-ins and `problems` with `NAME: DETAIL` strings when
present. These problems include excluded memos and omit runtime
injector failures. Use the returned `store` and `hash` for the edit.

## create_store

With the user's agreement, call `create_store` for an empty version
`1.0` store. Use a fresh filename and a store name distinct from the
ones already loaded.
This example creates `migrations.memo`. Skip it if you're using the
file from the first tutorial.

```json
{"file":"migrations","name":"example/migrations","description":"Database migration reviews"}
```

| Argument | Meaning |
| --- | --- |
| `file` (required) | Filename starting with an ASCII letter or digit. The remaining characters can also include `.`, `_` and `-`. The server appends `.memo` unless already present. |
| `name` (required) | Store name on one line. The slash in `example/migrations` belongs to the name. |
| `description` | Optional single line. Empty or omitted leaves it out. |
| `dir` | Existing directory, absolute or relative to `~` as in `~/rules`. Empty or omitted uses the config directory, creating it if needed. |

The server needs a config path and permission to create files in the
destination. It refuses to overwrite an existing file or symlink.
The tool never edits the config. Read `path`, `config` and `hash` in
`structuredContent`, then check which of these cases applies.

- **`loaded: true`** means the server already selects the file, for
  example through a glob. There is no `entry`. Use `show` immediately.
- **`entry`** gives the path for the user to add to `stores` in the
  existing config. If `config_text` is also present, the config file
  doesn't exist yet. Give the user that complete starting file.
  For a generated config, change the source settings instead.

Call `show` with the returned `path` as `store` once the file is loaded.
If the server started with `--store`, changing the config won't change
its selection. Restart with the intended stores or without the override.

## set_store

`set_store` replaces selected sections of one loaded store file. Pass `store`
(unique name or path as loaded) and preferably `hash` from `show`.
Each supplied array replaces **all items in that section**, in order.
Omit a section to keep it. Pass `[]` to remove it, including its
comments. Removing required properties from a valid file fails.

For a new `example/migrations` store with no existing `docs`, these
arguments supply descriptions for both values. If the section already
has other items, include those too.

```json
{
  "store": "example/migrations",
  "docs": [
    {"subject":"topic=migrations","text":"Changes to a database schema or its data"},
    {"subject":"activity=reviewing","text":"Examining a proposed change for problems"}
  ]
}
```

| Section | Items |
| --- | --- |
| `properties` | `key` and `value` for `version`, `name`, `description` or an `@` extension. Keep required properties when changing the description. |
| `imports` | `{"key":"import","value":"example/personal"}` uses the default alias. For an explicit alias use it as the key. |
| `types` | Attribute name and type, for example `{"key":"project","value":"string"}`. |
| `docs` | Required `subject` in filter notation (name or attribute) and optional single-line `text`. For a space use `"topic=release\\ notes"` in JSON. |
| `static` | Name and raw value, for example `{"key":"project","value":"roster"}` when the store types `project`. |

For example, `{"store":"example/migrations","static":[]}` removes
static values and leaves all other sections alone. The tool can't
edit programs, dynamic values, embedded stores or the config.

Success returns `structuredContent.hash` and optionally `warnings`
with new lint findings in this store. New problems prevent the edit.
A missing or empty `hash` skips the stale read check. On a mismatch,
read the store again and merge the change into the current arrays.

## write_memo

`write_memo` creates or replaces **one whole memo** in a loaded,
writable store file.
Pass `store` (unique name or path as loaded), `memo` (slug) and
`instructions` (string). Use the following arguments for a new
rollback memo in `example/migrations`.

```json
{
  "store": "example/migrations",
  "memo": "review-rollback",
  "pragmas": [
    {"key":"filter","value":"topic=migrations activity=reviewing"}
  ],
  "instructions": "Identify any data the rollback would fail to restore."
}
```

For an existing memo, start from `show` with that slug. Include its
`hash` and keep all the pragmas and annotations you still want.
Omitting either array has the same effect as passing `[]` for it.

- `memo` must be nonempty. Avoid `/`, line ends, surrounding whitespace,
  the names `.`, `..` and `store`, and a leading `@`.
- `pragmas` is an ordered array of `key` and `value` strings. Repeat
  `filter` for alternatives. With no filter the memo never matches.
  If a replacement accidentally cleared the filter, read the memo
  again and restore the `filter` item above along with the current
  instructions and any other items to keep.
- `state` defaults to `enabled`. Include
  `{"key":"state","value":"disabled"}` to keep a memo out of lookups.
- `annotations` uses the same item shape. `rationale` and `provenance`
  can span lines. Both arrays also accept `@` extension properties.
- `instructions` loses leading and trailing blank lines. Empty text
  leaves the memo in the file but out of answers.

**Position in the file.** A new memo goes last and a replacement
keeps its place by default. To move either, pass `before_memo` or
`after_memo` with a different slug that has instructions in this
store. Choose at most one. For example, if the same file also holds
`migration-summary`, adding `"after_memo":"migration-summary"` places
the rollback memo immediately after it in memo order.

**Order in an answer.** File order helps break ties. To require the
summary first when both match, add
`{"key":"after","value":"migration-summary"}` to `pragmas` for the
same store. If the summary lives in another store imported as
`personal`, use `personal/migration-summary` instead. `before`
reverses the constraint. Neither pragma selects the other memo.
See [answer order](../spec/memo.md#order).

**Result.** `structuredContent.hash` covers the whole file.
Optional `warnings` lists newly introduced lint findings in this store.
A new problem such as a filter containing `activity==reviewing`
prevents the write. Fix it to `activity=reviewing` and resubmit the
complete memo. The optional `hash` protects against stale edits only
when nonempty. On a mismatch [read and merge again](#concurrent-edits).

## delete_memo

`delete_memo` removes every `pragmas`, `annotations` and `instructions` entry for
one slug, including duplicates. This leaves store documentation and
other memos' ordering references in place.

```json
{"store":"example/migrations","memo":"review-rollback"}
```

`store` (unique name or exact loaded path) and `memo` (existing slug)
are required. Use only on a writable store file with the user's
agreement. For a shared file, consider a
[local exclusion](sharing.md#skip-one-shared-rule) instead.

Add `hash` from `show` to refuse deletion if the file changed. An
empty or omitted hash skips that check. If the slug is missing,
inspect the store with `show` before retrying. A second deletion
of the same memo is an error.

A successful edit returns `structuredContent.hash` for the remaining
file. Optional `warnings` lists new lint findings in that store. New
problems prevent the edit. Run `lint` with `{}` to catch references
left dangling in other stores too.

## Concurrent edits

`write_memo`, `delete_memo` and `set_store` accept an optional `hash`
of the whole file. A nonempty hash must match exactly. Pass the hash
from `show`, `create_store` or the last successful edit to the next
edit of that file. Wait for the result before sending a dependent
change. Omitting `hash` or passing `""` lets the tool start from
whatever file it finds.

For example, with the [migration store](first-memo.md#give-the-reminder-a-filter)
loaded, this `delete_memo` request deliberately uses a stale hash.
It fails without removing anything.

```json
{"store":"example/migrations","memo":"review-rollback","hash":"stale"}
```

```text
The store file changed since it was read; show it again and redo the edit
```

Recover by calling `show` with
`{"store":"example/migrations","memo":"review-rollback"}`.
Check the new contents against the agreed deletion. If it still
applies, construct the new arguments from that result. This JavaScript
example uses the fresh `structuredContent` as `shown`.

```js
const args = {store: shown.store, memo: shown.memo, hash: shown.hash}
```

For a replacement, reapply the intended change to the fresh items.
Just swapping the hash on an old replacement can erase another
writer's changes.

One server serializes edits. Across processes, `memo` waits up to
five seconds for a lock on the target file on Unix or on a neighboring
`.FILENAME.lock` file on Windows. After a timeout, retry with the
same hash. A filesystem without lock support can allow concurrent
edits. External editors may also ignore locks.

The server follows symlinks to a regular file. It needs write access
to the file and permission to create and rename a temporary file
beside it. It copies permission bits, checks the original file's
identity and contents again, then renames the replacement into place.
A writer that ignores locks can still race that last step.

## What an edit can change

`write_memo`, `delete_memo` and `set_store` can change only store files
selected by the server, including memos excluded from lookups. The
tools can't modify embedded stores, `store/values/dynamic` or
`store/bin/`. They don't run injectors. To work on a built-in, save
a copy using `dump` and let the user select the copy in the config.

Edits preserve unrelated entries and retain unchanged item lines
in their original form. Comments and broken lines can survive a
replacement even though `show` omits them. Removing a section removes
its contents too.

The server checks for new problems across the loaded stores, including
excluded memos, before saving. Existing problems needn't all be fixed
at once. A refusal leaves the file alone. A success with `warnings`
means the edit **was saved**. These are new lint findings for that
file only. Run `lint` for a full warning list and `check` for runtime
problems once you trust the stores.
