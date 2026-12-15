# memo plugin for Paseo

Registers the MCP server `memo mcp` for the agents Paseo runs. It adds nothing else: no system prompt text, no tools, no interface. The memos reach an agent through the instruction file of the user, see [docs/setup.md](../docs/setup.md).

The plugin brings `memo` along, on Linux and macOS, the same way the Claude Code plugin does: it writes the wrapper `claude-code/bin/memo` out with the pinned release, and the wrapper downloads that release on its first run. Updating the plugin updates `memo`. On Windows, and in a plugin installed from `main` or from a checkout, which pin no release, `memo` has to be on the PATH of the Paseo daemon ([docs/install.md](../docs/install.md)).

## Install and update

On the machine that runs the daemon:

```sh
paseo plugin install github:orbit-online/agent-memos:paseo
```

Agents that are open pick the server up when Paseo reopens them before the next prompt. Without `--ref`, Paseo installs the default branch of the repository. To update the plugin: `paseo plugin update memo`.

## How it works

`server/memo.ts` is a hook on `agent.open.before`. For an interactive open it adds `memo: { type: "stdio", command: <wrapper>, args: ["mcp"] }` to `request.mcpServers`, and leaves the launch alone when a server named `memo` is already there or the open is for history.

Paseo gives the code of a plugin no directory of its own, so the plugin carries the wrapper as text: `go generate` copies `claude-code/bin/memo` into `server/wrapper.ts`, and the release workflow writes the version and `checksums.txt` into `server/pin.ts` on the branch `stable`. On each open the hook makes sure that `<cache>/agent-memos/paseo/<version>` holds `bin/memo`, `version` and `checksums.txt` with those contents, with `<cache>` the `XDG_CACHE_HOME` of the daemon when it is absolute and `~/.cache` otherwise, and registers `bin/memo` there. It rewrites a file only when it differs. The wrapper keeps the binary in `<cache>/agent-memos/memo-<version>`.

Without a pin, on Windows, or when writing the files fails, the command is `memo` from the PATH; a failure goes to the log of the plugin.

Paseo compiles `index.server.ts` itself, so there is no `dist/` and no build step.

## Development

```sh
npm ci
npm run typecheck
npm test
```

Install a checkout as a plugin of its own with `paseo plugin install <checkout>/paseo --id memo-dev`, and run `paseo plugin reload memo-dev` after a change.
