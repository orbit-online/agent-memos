# Install memo

Choose the route that gives you access where you'll use it.

- [Connect your agent](#connect-your-agent) for guided setup and editing
  through the Model Context Protocol (MCP).
- [Install the command](#install-the-command) to try a memo in a terminal,
  use an agent's shell or [register a server yourself](#register-a-local-mcp-server).
- [Use Home Manager](#home-manager) to manage the command and config together.

A plugin can give an agent tools even when your terminal has no `memo`
command. Once the agent can call the tools, you'll still need to tell it
[when to ask for instructions](start.md).

If the server won't start or you're seeing an older version, see
[Installation problems](#installation-problems).

## Connect your agent

Pick one client below. For a client without a plugin, go to
[Register a local MCP server](#register-a-local-mcp-server).
After connecting, [check access from a new session](start.md#check-tool-access).

Some plugins start a launcher that downloads the release it needs from
GitHub on first use and checks the archive against the SHA-256 in the
plugin. If you're choosing a branch for one of these plugins, use
[`stable`](https://github.com/orbit-online/agent-memos/tree/stable).
It contains the launchers and their release manifest.

### Antigravity CLI

```sh
agy plugin install https://github.com/orbit-online/agent-memos
```

### Claude Code

In a Claude Code session, enter this command.

```text
/plugin install agent-memos --marketplace orbit-online/agent-memos
```

The plugin includes a [subagent hook](#claude-code-subagents) for its
MCP lookups.

### Claude Desktop

Download `memo.mcpb` from the
[latest release](https://github.com/orbit-online/agent-memos/releases/latest).
On Windows, install the bundle from **Settings → Extensions** in Claude
Desktop. Opening the file in Explorer won't install it. On macOS, open
the bundle in Claude Desktop.

### Codex

```sh
codex plugin marketplace add orbit-online/agent-memos
codex plugin add agent-memos@agent-memos
```

### Copilot CLI

```sh
copilot plugin marketplace add orbit-online/agent-memos
copilot plugin install agent-memos@agent-memos
```

### Gemini CLI

```sh
gemini extensions install https://github.com/orbit-online/agent-memos
```

### Grok Build

For the CLI, review the plugin before granting trust.

```sh
grok plugin marketplace add orbit-online/agent-memos
grok plugin install agent-memos --trust
```

For the desktop app, use the
[JSON settings](#json-settings-for-cline-roo-code-and-grok-build-desktop).

### oh-my-pi

```sh
omp plugin marketplace add orbit-online/agent-memos
omp plugin install agent-memos@agent-memos
```

### OpenClaw

Choose a permanent home for the clone. OpenClaw keeps a link to it.
Review the plugin and the capabilities you're accepting before installing.

```sh
git clone --branch stable https://github.com/orbit-online/agent-memos.git
openclaw plugins install --link ./agent-memos --force --accept-capabilities
```

### opencode

```sh
opencode plugin add 'github:orbit-online/agent-memos#stable::path:plugin'
```

If there's already a server named `memo`, the plugin keeps it.

### Paseo

With Paseo 0.19.2 or later, run this on the host running the daemon.

```sh
paseo plugin install github:orbit-online/agent-memos:paseo
```

In **Settings → Plugins → memo**, turn on **Download memo automatically**.
It starts off. Wait for the download to finish, then open a new interactive
session. If the session started during the download and has no `memo`
server, start it again. The plugin leaves an existing server named
`memo` in place.

Update with `paseo plugin update memo`. While the switch is on, the
plugin downloads the version it needs after an update. Turning it off
keeps the downloaded copy in use while the version matches. If the
settings show no pinned release, check that the plugin came from
[`stable`](https://github.com/orbit-online/agent-memos/tree/stable/paseo).
A copy from `main` has no release to download.

## Register a local MCP server

[Install the command](#install-the-command) on the machine that runs the
server. Register a **stdio** server named `memo` with command `memo` and
one argument, `mcp`. If the app can't find the executable, give its full
path as the command. The app starts the process.

Choose the instructions for your client, then
[check tool access](start.md#check-tool-access).

- [Hermes, Kilo Code, Pi or Crush](#register-memo-in-hermes-kilo-code-pi-or-crush)
- [Cline, Roo Code or Grok Build desktop](#json-settings-for-cline-roo-code-and-grok-build-desktop)
- [Goose or Orca](#register-memo-in-goose-or-orca)

If the agent only runs shell commands, skip registration and
[set up with the CLI](start.md#ask-for-guided-setup).
If you're writing the client, try a [complete round trip](client.md).

### Register memo in Hermes, Kilo Code, Pi or Crush

These clients need the [`memo` executable](#install-the-command) on `PATH`.

| Client | Run in a terminal |
| --- | --- |
| Hermes | `hermes mcp add memo --command memo --args mcp` |
| Kilo Code | `kilo mcp add memo -- memo mcp` |
| Pi | `pi mcp add memo --exposure direct -- memo mcp` |

For Crush, put this line in `~/.config/crush/crushrc`.

```text
mcp add memo --command memo --args mcp
```

### JSON settings for Cline, Roo Code and Grok Build desktop

Once you've [installed the command](#install-the-command), add the
`memo` entry to the existing `mcpServers` object. For a new file in
Cline or Roo Code, use the whole object below.

```json
{
  "mcpServers": {
    "memo": {
      "command": "memo",
      "args": ["mcp"]
    }
  }
}
```

| Client | File |
| --- | --- |
| Cline | `~/.cline/data/settings/cline_mcp_settings.json` |
| Roo Code | `.roo/mcp.json` |
| Grok Build desktop (formerly Cursor) | `~/.cursor/mcp.json` |

For Grok Build desktop, include `"type": "stdio"` alongside `"command"`
inside `"memo"`.

Cline and Roo Code don't receive the server instructions. Ask for
[guided setup](start.md#ask-for-guided-setup) explicitly and make sure
you [set up the startup lookup](start.md#start-each-session-with-memo).

### Register memo in Goose or Orca

First [install the command](#install-the-command).
In Goose, run `goose configure` and choose **Add Extension**. In Orca,
open **Settings → MCP servers → Custom server**. Use `memo` as the name
and `memo mcp` as the local command. If the client separates arguments,
enter `memo` as the executable and `mcp` as the sole argument.

### Claude Code subagents

Do you have rules that depend on `session.origin=agent`? The Claude Code
plugin already marks its own MCP `get` calls from subagents. If you
registered the server yourself or use Bash for lookups, you can add a
`PreToolUse` hook for that route. Skip this if you don't need to tell
subagents apart.

The hook changes tool inputs, which can trigger new permission prompts.
Choose the narrowest matcher that covers how your subagents use `memo`.

For a manually registered server named `memo`, merge the following into
Claude Code's hook settings. The command needs `memo` on the hook's `PATH`.

```json
{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "^mcp__memo__get$",
        "hooks": [
          { "type": "command", "command": "memo hook claude-code" }
        ]
      }
    ]
  }
}
```

For Bash lookups, use `^Bash$` as the matcher. To cover both routes,
use `^(Bash|mcp__memo__get)$`. The hook acts only on calls with an
`agent_id`. It adds `session.origin=agent` to an MCP lookup unless the
caller already supplied an origin. For Bash it prefixes **every subagent
command** with `export MEMO_CLAUDE_SUBAGENT=1;`.

## Install the command

Choose a [release archive](#release-archives), [Nix](#nix),
[Home Manager](#home-manager) or a [source build](#build-from-source).
Run `memo --version` in the shell that will use it. Once that works,
[write a memo by hand](first-memo.md) or
[register the command with your agent](#register-a-local-mcp-server).

### Release archives

On the [latest release](https://github.com/orbit-online/agent-memos/releases/latest),
choose the `agent-memos_` archive ending in the suffix for your machine.
The release includes `checksums.txt`. You can also
[verify the archive's provenance](#verify-a-release-archive) before unpacking.

| System | x86-64 | ARM64 |
| --- | --- | --- |
| Linux | `linux_amd64.tar.gz` | `linux_arm64.tar.gz` |
| macOS | `darwin_amd64.tar.gz` (Intel) | `darwin_arm64.tar.gz` (Apple silicon) |
| Windows | `windows_amd64.zip` | `windows_arm64.zip` |

On Linux or macOS, extract `memo` into a directory on your `PATH`.
For example, from the download directory, substitute the actual archive
name for `ARCHIVE.tar.gz`.

```sh
mkdir -p ~/.local/bin
tar -xzf ARCHIVE.tar.gz -C ~/.local/bin memo
~/.local/bin/memo --version
```

If the full path works but `memo --version` doesn't, add `~/.local/bin`
to your shell's `PATH`. If macOS quarantined a browser download, verify
the archive before removing the flag with
`xattr -d com.apple.quarantine ~/.local/bin/memo`.

On Windows, extract `memo.exe` to a directory on `PATH`. If Windows
blocks the verified file, open its **Properties** and select **Unblock**.
Open a terminal and run `memo --version`.

### Nix

```sh
nix profile add github:orbit-online/agent-memos
memo --version
```

### Home Manager

Add the input to your flake.

```nix
inputs.agent-memos.url = "github:orbit-online/agent-memos";
```

Include `inputs.agent-memos.homeModules.default` in your Home Manager
`modules` list, with `inputs` bound to your flake inputs. Enable the
command in your home configuration.

```nix
programs.agent-memos.enable = true;
```

To register the server for clients that read `programs.mcp.servers`,
also set these options.

```nix
programs.mcp.enable = true;
programs.agent-memos.mcp.enable = true;
```

Apply your configuration. The module installs `memo` and writes
`agent-memos/config.yaml` under your XDG config directory. If you
already maintain that file by hand, transfer its settings into
`programs.agent-memos.settings` before activation. The module prepends
the built-in stores through `programs.agent-memos.embeds`, so omit those
entries from `settings.stores` when keeping the defaults.

Once you've created [your first store](first-memo.md), put
`migrations.memo` beside the generated config and add the following
to your home configuration.

```nix
programs.agent-memos.settings.stores = [ "migrations.memo" ];
```

Keep any other store paths you use. Apply the change and
[check the rule](start.md#check-the-rule). An agent can also help
[set up the store](start.md#ask-for-guided-setup) after the first activation.
The generated config already exists, so ask explicitly.

### Build from source

From the root of an
[agent-memos checkout](https://github.com/orbit-online/agent-memos),
use Go 1.26.8 or later.

```sh
go build -o memo ./cmd/memo
./memo --version
```

On Windows use `go build -o memo.exe ./cmd/memo` and `.\memo.exe --version`.
Put the resulting executable on `PATH` for use outside the checkout.

## Installation problems

Identify which copy the agent starts. A launcher, an extension bundle
and a command on your shell's `PATH` can each have a different version.
If the agent can call `list` but never asks for rules, go to
[startup instructions](start.md#start-each-session-with-memo).

- [An older version starts](#a-plugin-starts-an-older-version)
- [The launcher can't use its cache](#the-launcher-cannot-write-or-run-its-cached-copy)
- [The download fails behind a proxy](#the-launcher-cannot-download-through-a-proxy)
- [Check a release archive](#verify-a-release-archive)

### A plugin starts an older version

Update the plugin in the client that installed it, then start a new
session. The launcher uses the release named in the plugin manifest.
Updating the command in your terminal leaves that selection unchanged.
For a manually registered server, check the executable path in the
client settings. For [Paseo](#paseo), check the download status on the
daemon host.

The launcher keeps versions side by side. It downloads a missing copy,
checks the archive and reuses the executable on subsequent starts.
It can remove older copies unused for over 30 days.

### The launcher cannot write or run its cached copy

Check the path in the error on the machine that runs the client. The
account running the launcher needs a private directory where it can
write and execute files. Keep other accounts from writing there. The
launcher trusts a cached executable on subsequent starts.

| Environment | Where the launcher looks |
| --- | --- |
| Recognised Claude Code marketplace layout | The plugin's directory under `plugins/data` |
| Otherwise, if `CLAUDE_PLUGIN_DATA` is an absolute path | That directory |
| Windows fallback | `%LOCALAPPDATA%\agent-memos` |
| Linux or macOS fallback | `$XDG_CACHE_HOME/agent-memos` for an absolute cache home, otherwise `~/.cache/agent-memos` |

Check the owner and permissions of an existing directory. On Unix the
launcher creates new directories with mode `0700` and leaves existing
permissions alone. If the cache is on a filesystem that forbids execution,
you can [register a local executable](#register-a-local-mcp-server) on a
filesystem that permits it.

### The launcher cannot download through a proxy

Check the environment of the app that launches the plugin. For HTTPS
the launcher uses the first nonempty value of `https_proxy`,
`HTTPS_PROXY`, `all_proxy` and `ALL_PROXY`, in that order. Check
`no_proxy` or `NO_PROXY` for hosts that bypass the proxy. The launcher
chooses the proxy again for each redirect and uses the platform's
certificate verifier.

If you use a release mirror, set `MEMO_PLUGIN_RELEASES` to the URL that
replaces `https://github.com/orbit-online/agent-memos/releases/download`.
Keep the tag and archive paths beneath it. The launcher still checks the
download against the hash in its manifest.

### Verify a release archive

Before unpacking, use the GitHub CLI to check that the project's release
workflow built the archive. Replace `ARCHIVE.tar.gz` with the downloaded
file's name, including the `.zip` suffix for Windows.

```sh
gh attestation verify ARCHIVE.tar.gz --repo orbit-online/agent-memos --signer-workflow orbit-online/agent-memos/.github/workflows/release.yaml
```

If verification fails, check the file against the assets on the
[release page](https://github.com/orbit-online/agent-memos/releases).
Verify the archive itself, before extracting `memo`.
