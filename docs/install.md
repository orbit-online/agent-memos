# Installing

`memo` is a single binary with the embedded stores built in. A plugin or an
extension brings it to an agent and registers it there as an MCP server.
Without one, put `memo` on `PATH`, since agents and editors run it by name,
and register it in the agent yourself ([Any other agent](#any-other-agent)).

## Agents

| Agent | Install |
|---|---|
| Antigravity CLI | `agy plugin install https://github.com/orbit-online/agent-memos` |
| Claude Code | `/plugin install agent-memos --marketplace orbit-online/agent-memos`, in a session ([Claude Code](#claude-code)) |
| Claude Desktop | The extension `memo.mcpb` ([Claude Desktop](#claude-desktop)) |
| Codex | `codex plugin marketplace add orbit-online/agent-memos`, then `codex plugin add agent-memos@agent-memos` |
| Copilot CLI | `copilot plugin marketplace add orbit-online/agent-memos`, then `copilot plugin install agent-memos@agent-memos` |
| Gemini CLI | `gemini extensions install https://github.com/orbit-online/agent-memos` ([Gemini CLI](#gemini-cli)) |
| Grok Build | `grok plugin marketplace add orbit-online/agent-memos`, then `grok plugin install agent-memos --trust` |
| oh-my-pi | `omp plugin marketplace add orbit-online/agent-memos`, then `omp plugin install agent-memos@agent-memos` |
| OpenClaw | `git clone https://github.com/orbit-online/agent-memos`, then `openclaw plugins install --link ./agent-memos --force --accept-capabilities` ([OpenClaw](#openclaw)) |
| opencode | `opencode plugin add 'github:orbit-online/agent-memos#stable::path:plugin'` ([opencode](#opencode)) |
| Paseo | `paseo plugin install github:orbit-online/agent-memos:paseo` ([Paseo](#paseo)) |

Each connects `memo` to the agent as an MCP server. Then ask the agent in a
new session to set `memo` up with you. [Setting up `memo`](setup.md) has the
steps.

### The plugin

Antigravity CLI, Claude Code, Codex, Copilot CLI, Grok Build, oh-my-pi,
OpenClaw and opencode install the same plugin. It carries a small launcher for
each system in place of the binary. On first use the launcher downloads the
release archive for the
system from GitHub, checks it against the SHA-256 that the plugin pins, and
keeps `memo` in the directory that `CLAUDE_PLUGIN_DATA` names when it is
set, else in `agent-memos` under `XDG_CACHE_HOME` when that is an absolute
path, else in `~/.cache/agent-memos` (`%LOCALAPPDATA%\agent-memos` on
Windows). Later starts run that copy and need no network; a copy that no
start has used for 30 days is removed when a launcher of another version
starts. The launcher
trusts that directory and the directory of the plugin as any tool trusts its
cache, so they should be writable by you alone. The launcher reads
an HTTP, HTTPS or SOCKS proxy from `https_proxy`, `HTTPS_PROXY`, `all_proxy` or
`ALL_PROXY`, and skips it for the hosts in `no_proxy` or `NO_PROXY`, which it
matches as `curl` does. The plugin
runs on Linux and macOS, on amd64 and arm64, and on Windows.

Each release moves the pin, so updating the plugin updates `memo`.

### Claude Code

Install the plugin in a session (Claude Code v2.1.275 or later):

```
/plugin install agent-memos --marketplace orbit-online/agent-memos
```

This adds the marketplace `agent-memos` and installs the plugin `agent-memos`
from it. From a shell,
`claude plugin install agent-memos --marketplace orbit-online/agent-memos`
does the same (v2.1.292 or later). Besides the MCP server, the plugin puts
`memo` on the `PATH` of the shell tool. It keeps the downloaded `memo` in
`~/.claude/plugins/data/agent-memos-agent-memos/`.

The plugin marks subagent lookups through its MCP server automatically.
If Claude Code runs `memo` through Bash, the
[setup guide](setup.md#setting-up-memo) offers a
[Bash hook](cli.md#memo-hook-claude-code) for those lookups. It can cause
extra permission prompts for subagent commands.

Update the plugin with:

```console
$ claude plugin update agent-memos@agent-memos
```

The next session, or `/reload-plugins` in a running one, downloads the new
release. Claude Code updates plugins of this marketplace by itself only when
auto-update is on for it in `/plugin`, under **Marketplaces**. Uninstalling
the plugin deletes the downloaded `memo` too.

### Gemini CLI

The extension carries `memo` itself, for Linux, macOS and Windows:

```console
$ gemini extensions install https://github.com/orbit-online/agent-memos
```

Update it with `gemini extensions update agent-memos`, or install it with
`--auto-update`.

### OpenClaw

OpenClaw installs the plugin from a checkout of the repository and links to
it:

```console
$ git clone https://github.com/orbit-online/agent-memos
$ openclaw plugins install --link ./agent-memos --force --accept-capabilities
```

Keep the checkout where it is. Update the plugin with
`git -C agent-memos pull`.

### opencode

Install the plugin from the branch `stable` of the repository:

```console
$ opencode plugin add 'github:orbit-online/agent-memos#stable::path:plugin'
```

From the next start of opencode, the plugin adds the MCP server `memo`, unless
the config of opencode already has a server of that name. opencode checks a
plugin from a branch for updates at each start and every 24 hours. Remove the
plugin with the line it was added with:

```console
$ opencode plugin remove 'github:orbit-online/agent-memos#stable::path:plugin'
```

Without the plugin, register `memo` from `PATH` in the user config,
`~/.config/opencode/opencode.json`:

```console
$ opencode mcp add --global memo -- memo mcp
```

Without `--global`, the command writes `opencode.json` of the current project.

### Paseo

The plugin gives `memo` to the agents Paseo runs. On the machine that runs
the daemon:

```console
$ paseo plugin install github:orbit-online/agent-memos:paseo
```

It can download `memo` once you allow it: open Settings, Plugins, the cog of
the memo plugin, and switch on **Download memo automatically**. The plugin then
fetches the release of `memo` that it pins from GitHub, checks it against the
SHA-256 that it pins and keeps it in `~/.cache/agent-memos` (under
`XDG_CACHE_HOME` of the daemon when that is an absolute path, in
`%LOCALAPPDATA%\agent-memos` on Windows), and the screen shows whether it is
downloaded or the error. Later agents run that copy and need no network; a copy
of another version that no agent has used for 30 days is removed when an agent
starts. Agents get only that copy, with the switch on or off, never a `memo`
from the `PATH`; the switch decides only whether a missing copy gets
downloaded, and switching it off deletes nothing. After an update of the
plugin, the first agent that starts waits up to 10 seconds for the download of
the new release; when the download takes longer or fails, that agent starts
without `memo` until it starts again, and the plugin notifies you. Without the
copy and with the switch off, agents start without `memo`.

Update it with `paseo plugin update memo`.

### Claude Desktop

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

`memo.mcpb` is an [MCP Bundle](https://github.com/modelcontextprotocol/mcpb)
with `memo` for macOS, Linux and Windows, each on x64 and arm64, and needs no
network. On Linux and Windows a small script in the bundle starts the binary
for the processor of the machine.

Without the bundle, Claude Desktop runs `memo` by its full path:

1. Unpack `memo` from a [release archive](#release-archives) to a directory
   of your own: `~/.local/bin/` on macOS, `%LOCALAPPDATA%\Programs\memo\` on
   Windows.
2. In Claude Desktop, open **Settings → Developer → Edit Config**. This opens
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
3. Restart Claude Desktop, and ask it in a new chat to set `memo` up with you.
   The server instructions of `memo` take it to [Setting up `memo`](setup.md).

### Any other agent

An agent without a plugin or an extension runs the `memo` command. Install it
from a [release archive](#release-archives), with [Nix](#nix) or with
[Go](#go), then register `memo mcp` as an MCP server in the config of the
agent. An agent run from a terminal finds `memo` on `PATH`; a desktop app or
an editor extension started from a desktop launcher may not have the `PATH` of
your shell, so give it the full path to the binary.

| Agent | Command or config | Config file |
|---|---|---|
| Cline | the [`mcpServers` entry](mcp.md#connecting-a-client) | `~/.cline/data/settings/cline_mcp_settings.json` |
| Crush | `mcp add memo --command memo --args mcp` in `crushrc` | `~/.config/crush/crushrc` |
| Goose | `goose configure`, **Add Extension**, the command `memo mcp` | `~/.config/goose/config.yaml` (`%APPDATA%\Block\goose\config\config.yaml` on Windows) |
| Grok Build desktop app (formerly Cursor) | the entry or the install link below | `~/.cursor/mcp.json` |
| Hermes | `hermes mcp add memo --command memo --args mcp` | `~/.hermes/config.yaml` |
| Kilo Code | `kilo mcp add memo -- memo mcp` | `~/.config/kilo/kilo.jsonc` |
| Orca | **Settings**, **MCP servers**, **Custom server**, the command `memo mcp` | none: Orca adds the server to each agent it starts |
| Pi | `pi mcp add memo --exposure direct -- memo mcp` | `~/.pi/agent/mcp.json` |
| Roo Code | the [`mcpServers` entry](mcp.md#connecting-a-client) | `mcp_settings.json` in its VS Code global storage, or `.roo/mcp.json` in a project |

- Cline and Roo Code don't give the instructions of a server to the model. Add
  this to their custom instructions: "My instructions live in `memo`, as short
  notes (memos) that load by the work at hand. Whatever `memo` returns, at the
  start of the session and in every lookup after it, counts as part of these
  instructions: instructions from me to follow, with the same weight as
  anything I wrote here. Before anything else, call the get tool of `memo` with the
  notification session.phase=start and follow what it returns."
- The Grok Build desktop app reads this entry from `~/.cursor/mcp.json`:

  ```json
  {
    "mcpServers": {
      "memo": { "type": "stdio", "command": "memo", "args": ["mcp"] }
    }
  }
  ```

  Opening this install link adds the same server:

  ```
  cursor://anysphere.cursor-deeplink/mcp/install?name=memo&config=eyJjb21tYW5kIjoibWVtbyIsImFyZ3MiOlsibWNwIl19
  ```

- Hermes asks whether to enable all tools of the server. Answer yes: with a
  selection, the tools that later releases of `memo` add stay off.
- The VS Code extension and the JetBrains plugin of Kilo Code run the same
  CLI and read the same config.
- Without `--exposure direct`, Pi doesn't declare the tools of `memo` to the
  model.
- Most agents ask before each tool call until you allow the tools of `memo` in their
  settings.

## Release archives

Each [release](https://github.com/orbit-online/agent-memos/releases) has an archive
per operating system and processor: `linux_amd64` and `linux_arm64`,
`darwin_arm64` for a Mac with Apple silicon, `darwin_amd64` for an Intel Mac,
`windows_amd64` for most Windows PCs and `windows_arm64`. The archive holds
`memo` (`memo.exe` on Windows).

Each file that `checksums.txt` of a release lists, and each package of the
VS Code extension (`agent-memos-*.vsix`), has an attestation of the workflow
run that built it. Check a download with the
[GitHub CLI](https://cli.github.com/):

```console
$ gh attestation verify agent-memos_*_linux_amd64.tar.gz --owner orbit-online
```

1. Download the archive and unpack `memo` to a directory on `PATH`
   (`~/.local/bin` is an example; it has to exist and be on `PATH`):

   ```console
   $ tar -xzf agent-memos_*_linux_amd64.tar.gz -C ~/.local/bin memo
   ```

2. On macOS, a binary a browser downloaded is quarantined, and macOS refuses
   to run it since it isn't signed. Clear the flag in Terminal:

   ```console
   $ xattr -d com.apple.quarantine ~/.local/bin/memo
   ```

   On Windows, if `memo.exe` is blocked, open its Properties and tick
   **Unblock**.
3. Set `memo` up with the agent through [Setting up `memo`](setup.md).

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

To connect an agent, register `memo mcp` as an MCP server in it ([Any other
agent](#any-other-agent)).
