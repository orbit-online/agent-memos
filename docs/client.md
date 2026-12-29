# Connect a custom client

For a script that needs instructions before a review, run `memo get`
as a child process. For an app that already speaks MCP, start
`memo mcp` and use its tools. If you're adding the server to an
existing agent, see [Register a local MCP server](install.md#register-a-local-mcp-server).

Both examples use Python 3.8 or later and the
[`memo` executable](install.md#install-the-command) on `PATH`.
Save the [first migration store](first-memo.md#give-the-reminder-a-filter)
as `migrations.memo` in your working directory. Both clients select
only this file, so you can try them without changing your config.
Review any other store before substituting it. Lookups can run
programs from the store.

## Call the command from a script

Save this as `review.py` beside the [migration store](first-memo.md#give-the-reminder-a-filter)
named `migrations.memo`. With `memo` on `PATH`, run
`python3 review.py` from that directory.

Get `doc=first-memo/give-the-reminder-a-filter` for the file offline.
Review any substitute first. A lookup can run the store's programs.

```python
import subprocess


def lookup(notification):
    result = subprocess.run(
        ["memo", "get", "--store=migrations.memo", "--", notification],
        check=True, stdout=subprocess.PIPE, encoding="utf-8",
    )
    return result.stdout


for facts in ("topic=migrations", "topic=migrations activity=reviewing"):
    print(lookup(facts), end="")
```

The first answer is just `OK`. The second starts with `OK` and includes
the instruction to identify data the rollback would fail to restore.

Pass the notification as a single argument. The shell quotes you see in
terminal examples aren't part of it. Values that contain spaces still
need the [notification syntax](../spec/memo.md#notifications) for
escaping them. Keep arbitrary user text out of the command line.
Choose concrete values from the task and the available listings.

`check=True` catches a failed process. To see why you also need to read
the response, try `activity==reviewing` in the second call. The process
can exit successfully with a `MALFORMED:` report.

## Call get through MCP

Save this as `review_mcp.py` beside the
[migration store](first-memo.md#give-the-reminder-a-filter) named
`migrations.memo`. With `memo` on `PATH`, run
`python3 review_mcp.py` in that directory. The example uses a single
request at a time and the MCP protocol revision `2025-06-18`.

Get `doc=first-memo/give-the-reminder-a-filter` for the file offline.
Use a trusted store. Even a client that calls only `get` can run
programs from the store.

```python
import json
import subprocess


def send(server, message):
    message["jsonrpc"] = "2.0"
    server.stdin.write(json.dumps(message) + "\n")
    server.stdin.flush()


def request(server, number, method, params):
    send(server, {"id": number, "method": method, "params": params})
    for line in server.stdout:
        reply = json.loads(line)
        if "id" not in reply:
            continue
        if "error" in reply:
            raise RuntimeError(reply["error"])
        if reply["id"] != number:
            raise RuntimeError("Unexpected response ID")
        return reply["result"]
    raise RuntimeError("memo closed the connection")


with subprocess.Popen(
    ["memo", "mcp", "--store=migrations.memo"],
    stdin=subprocess.PIPE, stdout=subprocess.PIPE, encoding="utf-8",
) as server:
    version = "2025-06-18"
    hello = request(server, 1, "initialize", {
        "protocolVersion": version,
        "capabilities": {},
        "clientInfo": {"name": "review", "version": "1"},
    })
    if hello["protocolVersion"] != version:
        raise RuntimeError("Unsupported protocol version")
    send(server, {"method": "notifications/initialized"})

    for number, facts in enumerate(
        ("topic=migrations", "topic=migrations activity=reviewing"), start=2
    ):
        result = request(server, number, "tools/call", {
            "name": "get", "arguments": {"notification": facts},
        })
        if result.get("isError"):
            raise RuntimeError(result["content"])
        print(result["content"][0]["text"], end="")
```

Expect `OK` alone, then `OK` and the rollback reminder. The server reads one
JSON-RPC message per line. Wait for the initialization reply before
sending the initialized notification. Send each tool call separately.
The server rejects batch arrays.

For an app with an MCP client library, let the library handle the
connection, timeouts and request IDs. Use `tools/list` to discover
tools. To discover the vocabulary for a task, call the tool named
`list` with `{}` for names or `{"name":"activity"}` for one name's
values. The distinction matters when the connection works but the
agent has no idea which facts to pass.

## Handle an incomplete answer

Keep the full text of each lookup available to the caller. A tool
result can contain a report even when the MCP call succeeded. For
`get` and `list`, inspect the beginning of the text.

| First lines | What the client can do |
| --- | --- |
| `OK` alone | Accept an empty answer. No instruction matched a `get` request. |
| `OK` with text below it | Keep the scopes with the instructions, or present the listing. |
| `MALFORMED:` | Show the rejected attribute, correct the request and retry. |
| `BROKEN:` | Surface the setup problem to the user. Repeating the same request can give the same partial answer. |

Both kinds of report can precede usable text. Read all leading reports
and preserve what follows. If your application needs a particular rule
before proceeding, check that it arrived. A successful call alone
can't establish that.

## Switch from the example to the user's stores

Remove `--store=migrations.memo` to use the normal config. For an
application-specific config, replace it with `--config=PATH`. Use an
absolute path if the working directory can change. Let the user
decide which stores to trust. An MCP host that only needs lookups can
expose just `list` and `get` to its agent.

The MCP server reads the config again for each tool call. Its offer
of setup comes from server instructions chosen when it starts.
If your client doesn't present those instructions, provide a way to
[opt into setup](start.md#ask-for-guided-setup).

Compare the MCP `injected` tool with `memo show injected` in the
intended shell. The built-in base store supplies `path` for a CLI
call. Over MCP the server's working directory might have little to
do with the user's task, so the base store omits it. If you know the
project path, include it explicitly in the notification, using an
[absolute path](../spec/memo.md#path).

Finally, [verify delivery in a fresh session](start.md#verify-a-fresh-session).
A client can have a working server connection and still ask for the
right instructions too late.
