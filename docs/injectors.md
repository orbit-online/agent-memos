# Injectors

An injector is a program that supplies facts for a call. It runs with
the permissions and environment of `memo`. Review a store's commands
and programs before loading it. Excluding its memos or supplying a
value yourself doesn't stop the program from running.

| Interface | Runs injectors |
| --- | --- |
| CLI | `get`, `list`, `show injected` and ordinary `check`. Only `check` accepts `--no-injectors`. |
| MCP | `get`, `list`, `injected` and `check`, even when reporting on just one store |
| Language server | Never |

For a static review, run `memo check --no-injectors` and `memo lint`.
Once you trust the stores, compare `memo show injected` with the MCP
`injected` tool. Each call runs the selected programs again, in store
order. Keep them quick. An agent may make several listings at startup.

## Platform selection

Write one command per key in `store/values/dynamic`. Each store runs
at most one injector. The first available key in the applicable row
wins, regardless of line order.

| System | Preference |
| --- | --- |
| Linux | `linux`, `unix`, `default` |
| macOS | `darwin`, `unix`, `default` |
| Windows | `windows`, `default` |
| Other | `unix`, `default` |

With no applicable key the store contributes only its static values.
If the selected program fails, `memo` doesn't try the next key.

Here is a complete store for a directory where `project.txt` marks
the Roster project. Use it in place of the
[Unix example](customise.md#detect-the-project-in-a-directory).
Both programs check for `roster` on the first line. Save that line
with a final newline. With no file they print nothing.

```text
-- store/properties --
version=1.0
name=example/local-project
-- store/types --
project=string
-- store/values/dynamic --
unix=detect-project
windows=powershell -NoProfile -NonInteractive -Command &($env:MEMO_BIN+'\detect-project.ps1')
-- store/bin/detect-project --
#!/bin/sh
if [ -f ./project.txt ] && IFS= read -r project < ./project.txt && [ "$project" = roster ]; then
    printf '%s\n' 'project=roster'
fi
-- store/bin/detect-project.ps1 --
if (Microsoft.PowerShell.Management\Test-Path -LiteralPath ./project.txt -PathType Leaf) {
    $project = Microsoft.PowerShell.Management\Get-Content -LiteralPath ./project.txt -TotalCount 1
    if ($project -ceq 'roster') { 'project=roster' }
}
```

Save as `local-project.memo`. With both files in the working
directory, `memo show injected --store=local-project.memo` should
print `project=roster`. The Windows branch needs `powershell` on
`PATH` and permission to run the extracted script. A local execution
policy can prevent this.

## PowerShell startup cost

On Windows, searching for modules can take longer than the work of
a short-lived injector. Qualify cmdlets with their module, as in
`Microsoft.PowerShell.Management\Get-Content` in the
[session store](https://github.com/orbit-online/agent-memos/blob/main/stores/session.memo).
For dates, the [base store](https://github.com/orbit-online/agent-memos/blob/main/spec/base.memo) uses .NET with an
explicit format and invariant culture so the output fits `full-date`
regardless of the user's locale.

```powershell
'date=' + [DateTime]::Now.ToString('yyyy-MM-dd', [Globalization.CultureInfo]::InvariantCulture)
```

## Command arguments

A command in `store/values/dynamic` consists of a program name followed
by optional arguments. `memo` starts the program directly. It doesn't
run the line through a shell, expand variables or interpret quotes,
pipes or redirections. An explicitly invoked interpreter can do so.

- Spaces and tabs separate arguments. Prefix a literal space, tab or
  backslash with `\`. Other backslashes stay in the argument.
- For example, `C:\Program\ Files\Tools\detect.exe roster` names
  `C:\Program Files\Tools\detect.exe` and passes `roster` as one
  argument. Putting quotes around the filename would pass quote
  characters and still split at the space.
- If the first word exactly names a `store/bin/NAME` entry, that
  program wins. Otherwise normal system command resolution applies.
  Other arguments aren't rewritten to point into the store.

## Programs and environment

Each `store/bin/NAME` contains one program as [free-form text](format.md#keys-and-text).
Use a single local filename. Avoid path separators, drive prefixes
and Windows device names such as `CON`. Include an interpreter line
for a Unix script. On Windows, invoke the interpreter explicitly for
a script and locate it through `MEMO_BIN`.

The injector starts in the working directory of `memo`. For an MCP
server that can be unrelated to the agent's project. **Standard
input is empty.** The injector doesn't receive the lookup text on
stdin. It inherits the process environment except that `memo` clears
and supplies the following variables for the call.

| Variable | Value |
| --- | --- |
| `MEMO_TRANSPORT` | `cli` or `mcp` |
| `MEMO_BIN` | Temporary directory containing this store's programs, including helpers |
| `MEMO_MCP_META` | JSON when available over MCP. Unset on the CLI. |

For MCP calls declaring protocol version `2026-07-28` or later in
`_meta`, the variable carries the whole request metadata object.
Earlier or unversioned calls get only initialization client info when
available. Above 32,752 encoded bytes the variable is omitted and
the injector still runs. See [request metadata](mcp.md#request-metadata).

`memo` tries an absolute `XDG_RUNTIME_DIR` first. If it can't create
the directory there, it uses the system temporary directory
(`TMPDIR` on Unix, `TMP` on Windows). The location must allow the
program to run.
The directory is removed after the run. Don't cache `MEMO_BIN` or
assume its files will outlive the injector.

## Standard output

Write one raw `NAME=VALUE` per line. The first `=` separates the name
from the value. Spaces, additional `=` signs and backslashes in a
value are literal. Use LF or CRLF. Blank lines are ignored. Repeat
a name for multiple values. Write absolute paths for `path` values.

```text
project=roster
UNSCOPED: project
```

The second line is optional. `UNSCOPED: ` followed by names separated
by single spaces keeps those injected facts available for matching
while omitting their constraints from scope labels. Static values
already work this way. An explicit value for the name restores its
constraint to the scope.

Declare every emitted name in this store's `store/types`. For a given
name, only the last store typing it contributes values. Its static
and dynamic values combine. A failed injector doesn't restore an
earlier store's values. A malformed output line or untyped attribute
is reported and dropped. Names beginning with `@` are reserved for
extensions and ignored by default. Other valid lines from a
successful run can still contribute.

## Standard error

Use `NAME=PROBLEM` optionally followed by one space and a detail.
For example, `project=stale project.txt needs an update` on stderr
reports `stale` against `project`. Other stderr text becomes one
`injector` problem, even with exit status 0. Keep routine logging off
both streams. Reports can reach the agent.

Exit 0 to keep valid stdout, including when there was nothing to
inject. A nonzero exit discards all the program's values. Its stderr
can still explain the failure.

## Limits and background processes

Each program gets **5 seconds on Unix** or **60 seconds on Windows**.
The output limit is **1 MiB per stream**, measured separately on
stdout and stderr. Failure to start, a timeout or exceeding either
output limit discards the entire injector result.

On timeout, cancellation or output overflow, `memo` can kill the
injector's process group on Unix. On Windows it can kill only the
direct process. Descendants can survive.

When the injector exits on its own, background processes can keep
running on either platform. If a child keeps an output pipe open,
`memo` allows up to one more second for it to close. That delay alone
doesn't turn a successful exit into a failure. Finish writing results
before exiting and close or redirect both streams for any background
work.
