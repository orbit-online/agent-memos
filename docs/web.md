# Web page

`memo serve` serves a page to browse the stores of the config, see what a call
answers and why, and edit memos. It reads the config and loads the stores again
on every request, so the page shows edits made anywhere, in an editor or
through MCP, and stores the config gains.

```console
$ memo serve
http://127.0.0.1:39117/#token=5f0c2a...
```

memo opens the address it prints in the default browser (`xdg-open` on
Linux, `open` on macOS). With `--no-open` it doesn't, and you open it yourself.
memo picks a free port on `127.0.0.1` each time.
The token in the address lets that browser tab use the page; another tab or
program without it gets nothing from it.

## Answer

The field at the top is the notification N of `memo:get:N`. Type it, or click
values in the sidebar to add and remove attributes. The answer is what `memo
get` prints for it, with each memo's slug, store and size above its text, and
a bar of the bytes each store adds. The header shows the total, with a rough
token count (bytes / 4).

The answer is for an agent of the transport picked beside the field, `cli` or
`mcp`, which decides the attribute `transport` and the memos that filter on it.
memo runs the stores' injectors for every answer, as it does for `memo get`.

A lookup in a memo's text, such as `` `memo:get:topic=memo` ``, is a link that
loads its notification.

## Sidebar

The sidebar lists every attribute name the stores type, inject or filter on,
with its type and the values filters use. The number after a value is how many
filters use it. A dashed value has no documentation; hover over a name or value
for its documentation. **Injected** lists the attributes the stores inject;
one struck through comes from a store that isn't the last to claim its name.

## Memos

**Memos** shows every memo of every store as a card, absent ones dimmed:
its filters, its `before` and `after` pragmas, its `@` annotations, its
problems and warnings, and the start of its text. A disabled memo says so, and
whether the config disables it ([Disabling memos](config.md#disabling-memos)). A card with a green frame is
in the answer. With a notification given, it shows only the memos whose
filters name each of its values, the memos the sidebar's numbers count. Search
covers slugs, filters, rationale and text. **Group by** groups the cards by the
value of an `@` annotation, such as `@kind`.

Click a card or a slug in the answer to open the memo. With a notification
given, it says whether the memo is in the answer, and checks each constraint
of each filter against the notification:

```
filter 1 doesn't cover
✓ topic=go          have go
✗ activity=coding   have review
```

Each constraint is checked on its own. A filter with two constraints on one
attribute name can fail although each holds; the line above the constraints
gives the filter's result.

## Lookups

**Lookups** starts from the memos in the answer and follows each `memo:get`
lookup in their text to the memos its notification covers, then the lookups
in those, and so on: what an agent loads when it follows every lookup. A memo
that is already in the answer, or higher up in its branch, ends the branch. A
lookup that covers no memo is marked. The line above the tree gives the number
of memos reached and their size.

## Problems

**Problems** lists what [`memo check`](cli.md#memo-check) and
[`memo lint`](cli.md#memo-lint) report, grouped by problem. With a notification
given, it lists only those in the memos **Memos** shows for it. The badge in the
header opens it.

## Editing

An open memo of a store file has **Edit**, **Move up**, **Move down** and
**Delete**. **New memo** starts a memo in the store picked under **Memos**
(the first store file without one), with the notification as its filter. The
editor has the memo's pragmas, annotations and instructions as
[`show`](mcp.md) gives them.

Edits are those of [MCP](mcp.md): memo refuses an edit that gives the stores
problems they didn't have, or that was made on a file that changed since the
editor opened it, and shows why. It edits store files only, never an embedded
store, and never a store's injectors or programs. When a store file changes
while you edit, the page says so; your save will then be refused, so copy your
text before reloading.
