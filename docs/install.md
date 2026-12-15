# Installing

`memo` is a single binary with the embedded stores built in. Put it on `PATH`,
since agents and editors run it by name. An agent app that starts it as an MCP
server, such as Claude Desktop, runs it by its full path instead.

## Claude Code on Linux and macOS

The Claude Code plugin of agent-memos registers `memo mcp` as an MCP server
and puts `memo` on the `PATH` of the shell tool. Install it in a session
(Claude Code v2.1.292 or later):

```
/plugin install memo --marketplace orbit-online/agent-memos
```

This adds the marketplace `agent-memos` and installs the plugin `memo` from
it. From a shell, `claude plugin install memo --marketplace orbit-online/agent-memos`
does the same.

The plugin carries a short script in place of the binary. On first use the
script downloads the release archive for the system from GitHub, checks it
against the SHA-256 that the plugin pins, and keeps `memo` in
`~/.claude/plugins/data/memo-agent-memos/`. Later starts run that copy and
need no network. The download needs `curl` or `wget`, and `sha256sum` or
`shasum`. The plugin runs on Linux and macOS, on amd64 and arm64.

Each release moves the pin. Update the plugin with:

```console
$ claude plugin update memo@agent-memos
```

The next session, or `/reload-plugins` in a running one, downloads the new
release. Claude Code updates plugins of this marketplace by itself only when
auto-update is on for it in `/plugin`, under **Marketplaces**. Uninstalling
the plugin deletes the downloaded `memo` too.

Then ask Claude in a new session to set `memo` up with you. [Setting up
`memo`](setup.md) has the steps.

## Other agents

The same plugin serves the agents below. It downloads the `memo` release it
pins, checks the SHA-256 and keeps the binary in `~/.cache/agent-memos`. Linux
and macOS only.

| Agent | Install |
|---|---|
| Codex | `codex plugin marketplace add orbit-online/agent-memos`, then install `memo` from `/plugins` |
| Copilot CLI | `copilot plugin install orbit-online/agent-memos` |
| Antigravity CLI | `agy plugin install https://github.com/orbit-online/agent-memos` |
| Grok Build | `grok plugin marketplace add orbit-online/agent-memos`, then `grok plugin install memo --trust` |
| OpenClaw | `openclaw plugins install git:github.com/orbit-online/agent-memos --force` |

Gemini CLI installs an extension that carries `memo` itself:

```console
$ gemini extensions install https://github.com/orbit-online/agent-memos
```

Update it with `gemini extensions update memo`, or install it with
`--auto-update`.

Paseo gives `memo` to the agents it runs through a plugin. It needs `memo` on
the `PATH` of the Paseo daemon, from one of the installs on this page. On the
machine that runs the daemon:

```console
$ paseo plugin install github:orbit-online/agent-memos:paseo
```

[MCP](mcp.md) has the entry for agents without a plugin system.

## macOS and Windows with Claude Desktop

1. Download
   [`memo.mcpb`](https://github.com/orbit-online/agent-memos/releases/latest/download/memo.mcpb)
   from the latest release.
2. In Claude Desktop, open **Settings → Extensions** and drag `memo.mcpb` onto
   the page, or choose **Advanced settings → Install extension** and pick the
   file. Confirm the installation. This adds `memo` as an MCP server, with
   nothing to edit. On Windows, opening the file from Explorer doesn't work:
   Claude Desktop doesn't register `.mcpb` files there.
3. Ask Claude in a new chat to set `memo` up with you. The server
   instructions of `memo` take it to [Setting up `memo`](setup.md).

`memo.mcpb` is an [MCP Bundle](https://github.com/anthropics/mcpb): `memo` for
macOS (Apple silicon and Intel) and for Windows on x64.

### By hand

Each [release](https://github.com/orbit-online/agent-memos/releases) has an archive
per operating system and processor: `darwin_arm64` for a Mac with Apple
silicon, `darwin_amd64` for an Intel Mac, `windows_amd64` for most Windows PCs.
The archive holds `memo` (`memo.exe` on Windows).

1. Download the archive and unpack `memo` to a directory of your own:
   `~/.local/bin/` on macOS, `%LOCALAPPDATA%\Programs\memo\` on Windows.
2. On macOS, a binary a browser downloaded is quarantined, and macOS refuses
   to run it since it isn't signed. Clear the flag in Terminal:

   ```console
   $ xattr -d com.apple.quarantine ~/.local/bin/memo
   ```

   On Windows, if `memo.exe` is blocked, open its Properties and tick
   **Unblock**.
3. In Claude Desktop, open **Settings → Developer → Edit Config**. This opens
   `claude_desktop_config.json` (`~/Library/Application Support/Claude/` on
   macOS, `%APPDATA%\Claude\` on Windows). Add `memo` to `mcpServers`, with the
   full path to the binary:

   ```json
   {
     "mcpServers": {
       "memo": { "command": "/Users/u/.local/bin/memo", "args": ["mcp"] }
     }
   }
   ```

   On Windows, the command is the path to `memo.exe`, with each `\` doubled:
   `"C:\\Users\\u\\AppData\\Local\\Programs\\memo\\memo.exe"`.
4. Restart Claude Desktop, and ask it in a new chat to set `memo` up with you.
   The server instructions of `memo` take it to [Setting up `memo`](setup.md).

## Linux, and CLI agents on any OS

The release archives for Linux are `linux_amd64` and `linux_arm64`, the
others are as in [By hand](#by-hand). Unpack `memo` to a directory on `PATH`
(`~/.local/bin` is an example; it has to exist and be on `PATH`):

```console
$ tar -xzf agent-memos_*_linux_amd64.tar.gz -C ~/.local/bin memo
```

On macOS, clear the quarantine flag as in [By hand](#by-hand). Then set `memo`
up with the agent through [Setting up `memo`](setup.md).

## Nix

The flake of the repository has `memo` as its default package. Add it to your
profile:

```console
$ nix profile add github:orbit-online/agent-memos
```

Or run it once without installing it:

```console
$ nix run github:orbit-online/agent-memos -- get -- 'topic=memo activity=using'
```

In a Home Manager config, add the flake as an input and import its module:

```nix
inputs.agent-memos.url = "github:orbit-online/agent-memos";
```

```nix
imports = [ inputs.agent-memos.homeModules.default ];
programs.agent-memos = {
  enable = true;
  settings.stores = [ "go.memo" ];
};
```

`settings` is written to `~/.config/agent-memos/config.yaml` ([Config](config.md))
and checked against the config schema when the config is built. The module
puts the stores `memo` ships first; `embeds` picks which (all of them unless
set). Other modules add their own stores with `mkOrder`, between `embeds`
(`mkBefore`) and the end (`mkAfter`). `programs.agent-memos.configFile` is
the built file, for mounting it somewhere else, such as in a sandbox.
`mcp.enable` adds `memo mcp` to Home Manager's `programs.mcp.servers`
([MCP](mcp.md)).

## Go

Build a static binary from a checkout with the Go version that `go.mod` names,
or later:

```console
$ git clone https://github.com/orbit-online/agent-memos
$ cd agent-memos
$ CGO_ENABLED=0 go build ./cmd/memo
```

This writes `memo` to the checkout. Move it to a directory on `PATH`, such as
`~/.local/bin`.

## Checking the install

`memo check` loads the configured stores and prints their problems. Without a
config file it loads the [embedded stores](stores.md), which have none:

```console
$ memo check
$ echo $?
0
```

To connect an agent, register `memo mcp` as an MCP server in it ([Connecting a
client](mcp.md#connecting-a-client)).
