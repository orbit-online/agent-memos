# <img src="assets/icon.png" width="40" height="40" align="absmiddle" alt=""> memo plugin for Paseo

Registers the MCP server `memo mcp` for the agents Paseo runs. Beside it the plugin has one settings screen and adds no tools, and no system prompt text unless an agent starts without `memo`. The memos reach an agent through the instruction file of the user, see [docs/start.md](../docs/start.md).

The plugin can bring `memo` along on Linux, macOS and Windows once the user allows it: the switch **Download memo automatically** in the settings of the plugin (Settings, Plugins, the cog of the plugin). It then downloads the pinned release itself. Updating the plugin updates `memo` while the switch stays on. Agents get only the copy that the plugin downloaded for the pinned release. A plugin installed from `main` or from a checkout pins no release and gives agents no `memo`.

## Install and update

On the machine that runs the daemon:

```sh
paseo plugin install github:orbit-online/agent-memos:paseo
```

Agents that are open pick the server up when Paseo reopens them before the next prompt. Without `--ref`, Paseo installs the default branch of the repository. To update the plugin: `paseo plugin update memo`.

## How it works

`server/memo.ts` is a hook on `agent.open.before`. For an interactive open it adds `memo: { type: "stdio", command: <command>, args: ["mcp"] }` to `request.mcpServers`, and leaves the launch alone when a server named `memo` is already there or the open is for history.

The release workflow writes the version and `checksums.txt` into `server/pin.ts` on the branch `stable`.

The switch is the field `automatic` of the host settings document `download` (`shared/download.ts`), which the client writes and the server reads. It decides only whether a missing copy gets downloaded:

- Without a pin, or on a system without a release archive: no server and no notification; the settings screen shows that.
- The copy there, switch on or off: the hook sets the mtime of the copy, removes the other regular files `memo-*` beside it whose mtime is older than 30 days, and registers the copy. The copy is `<cache>/agent-memos/memo-<version>`, with `<cache>` the `XDG_CACHE_HOME` of the daemon when it is absolute and `~/.cache` otherwise, and `%LOCALAPPDATA%\agent-memos\memo-<version>.exe` on Windows.
- Switch off and the copy missing: the hook adds no server and sends one notification per start of the plugin, with a key, whose tap opens the settings screen. Nothing is written.
- Switch on and the copy missing: the hook starts the download, or joins the one that runs, and waits for it at most 10 seconds (`WAIT_MS`). When the copy is there by then, it registers the copy. When the download failed, it goes on at once; when it failed or is still running, the hook adds no server and sends one notification per start of the plugin that the agent started without memo. The download goes on after the 10 seconds, so that the next open finds the copy.

The hook registers only the copy that the plugin downloaded for the pinned release: never `memo` from the PATH and never a copy of another release.

In each case above where an interactive agent starts without `memo` (switch off, download failed or still running, no place for the copy), the hook appends one paragraph to `request.appendSystemPrompt` (`missingText` in `server/memo.ts`). It names the case and the version, points at the switch, and asks the agent to tell the user in the first reply. Without a pin, on a system without a release archive, for a history open and when the launch has a server named `memo`, it appends nothing.

The download (`server/release.ts`) fetches `agent-memos_<version>_<os>_<arch>` from the GitHub release over HTTPS only, follows redirects to HTTPS only, and gives up past 128 MiB or 120 seconds. It checks the SHA-256 against the pin before it reads the archive, takes `memo` from the `.tar.gz` or `memo.exe` from the Windows `.zip` (`server/archive.ts`), writes it to a temporary file beside the copy, named after the copy so that the 30 day rule covers it, and renames it into place. A rename that fails while the copy is there counts as done. One download runs at a time.

The RPC `download.install` starts the download and returns at once; `download.state` reports the pinned version, the place of the copy, whether it is there, whether a download runs and the last error, and the screen polls it while a download runs. When the switch goes off, the server stops a running download, whose temporary file goes, and deletes nothing else; it does so when the settings subscription reports the change or at the next RPC, whichever comes first.

Paseo compiles `index.server.ts` and `index.client.tsx` itself, so there is no `dist/` and no build step.

## Development

```sh
npm ci
npm run typecheck
npm test
```

The tests serve fake releases from a local HTTP server, without the network.

Install a checkout as a separate plugin with `paseo plugin install <checkout>/paseo --id memo-dev`, and run `paseo plugin reload memo-dev` after a change. Such a copy pins no release, so it gives agents no `memo`; to try the download, write a pin into `server/pin.ts` by hand.
