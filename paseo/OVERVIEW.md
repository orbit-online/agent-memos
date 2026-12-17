Gives every agent Paseo runs the `memo` MCP server, so the agent can read the memos that apply to its work.

The plugin adds one MCP server named `memo`, started as `memo mcp`, each time an interactive agent opens. It adds no tools, and adds instructions to the system prompt only when an agent starts without `memo`: they tell the agent why and ask it to tell you in the first reply. The server reads the memo stores of the user from the config file of `memo`, and when there is none it tells the agent to offer the user a setup. The setup ends in the instruction file of the user, which is where the session start belongs.

## Setup

On Linux, macOS and Windows the plugin can download `memo` for you, and does so only after you allow it: in Settings, Plugins, the cog of the memo plugin, switch on **Download memo automatically**. The screen names what it downloads and from where before you switch it on. Until then the plugin downloads nothing and writes no files, and agents start without the `memo` server; the plugin sends one notification per start of the daemon that leads to the switch.

What the download is: each release of the plugin pins a release of `memo`, with the SHA-256 checksums of the archives of that release. Switching on makes the plugin download the release archive of `memo` for the machine from the GitHub release of orbit-online/agent-memos over HTTPS, check it against the pinned SHA-256, refuse it on a mismatch, and keep the binary in `~/.cache/agent-memos` (under `XDG_CACHE_HOME` instead, when that is an absolute path; in `%LOCALAPPDATA%\agent-memos` on Windows), readable only by the daemon user on Linux and macOS. It needs no other program. A copy of another version that no agent has used for 30 days is removed when an agent starts. The screen shows whether the pinned release is downloaded, the download while it runs, or the error. While the switch is on and the pinned release is missing, for example after a failed download, a button downloads it.

Agents get the copy that the plugin downloaded for the release it pins whenever that copy is there, with the switch on or off, and never a `memo` from the PATH or a copy of another release. The switch decides only whether the plugin downloads a missing copy, and it covers the releases that the installed plugin pins until you switch it off. After an update of the plugin, the first agent that starts waits up to 10 seconds for the download of the newly pinned release. When the download takes longer or fails, that agent starts without `memo`, and the plugin notifies you once per start of the daemon. An agent gets `memo` only when it starts, so that agent has none until it starts again; the download goes on, and agents that start once it is done get the new release. Switching off stops a running download and deletes nothing.

In a copy of the plugin without a pinned release (one installed from `main`), and on a system for which there is no release archive, the plugin downloads nothing and gives agents no `memo`; the settings screen shows that. An agent whose launch already has an MCP server named `memo` keeps that one.

Requires Paseo 0.19.2 or later.

## Data and limits

Apart from the download and the files above, the plugin reads and writes nothing and makes no network requests. The `memo` process runs with the access of the daemon user, reads the stores named in the config file of `memo`, and sends nothing to a remote host. What an agent reads from `memo` goes to the provider of that agent, like the rest of its context. Providers without MCP support fail to open an agent while the plugin gives them the `memo` server.
