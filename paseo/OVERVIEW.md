Gives every agent Paseo runs the `memo` MCP server, so the agent can read the memos that apply to its work.

The plugin adds one MCP server named `memo`, started as `memo mcp`, each time an interactive agent opens. It adds no instructions to the system prompt, no tools of its own and no interface. The server reads the memo stores of the user from the config file of `memo`, and when there is none it tells the agent to offer the user a setup. The setup ends in the instruction file of the user, which is where the session start belongs.

Setup: the `memo` binary has to be on the PATH of the Paseo daemon, on Linux or macOS. The plugin does not download it. An agent whose launch already has an MCP server named `memo` keeps that one.

The plugin makes no network requests and reads no files. The `memo` process it starts runs with the access of the daemon user, reads the stores named in the config file of `memo`, and sends nothing to a remote host. Providers without MCP support fail to open an agent while the plugin is enabled. Requires Paseo 0.19.2 or later.
