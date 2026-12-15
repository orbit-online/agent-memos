# memo plugin for Paseo

Registers the MCP server `memo mcp` for the agents Paseo runs. It adds nothing else: no system prompt text, no tools, no interface. The memos reach an agent through the instruction file of the user, see [docs/setup.md](../docs/setup.md).

`memo` has to be on the PATH of the Paseo daemon, on Linux or macOS ([docs/install.md](../docs/install.md)). The plugin does not download it, so updating `memo` is done with the package manager that installed it.

## Install and update

On the machine that runs the daemon:

```sh
paseo plugin install github:orbit-online/agent-memos:paseo
```

Agents that are open pick the server up when Paseo reopens them before the next prompt. Without `--ref`, Paseo installs the default branch of the repository. To update the plugin: `paseo plugin update memo`.

## How it works

`server/memo.ts` is a hook on `agent.open.before`. For an interactive open it adds `memo: { type: "stdio", command: "memo", args: ["mcp"] }` to `request.mcpServers`, and leaves the launch alone when a server named `memo` is already there or the open is for history.

Paseo compiles `index.server.ts` itself, so there is no `dist/` and no build step.

## Development

```sh
npm ci
npm run typecheck
npm test
```

Install a checkout as a plugin of its own with `paseo plugin install <checkout>/paseo --id memo-dev`, and run `paseo plugin reload memo-dev` after a change.
