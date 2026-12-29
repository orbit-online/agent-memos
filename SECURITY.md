# Security

## Reporting

Report a vulnerability through **Report a vulnerability** on the Security tab
of this repository. Don't open a public issue for it.

## Trust model

A store can carry injector programs, which `memo` runs on a lookup and on
`memo check` ([Injectors](spec/memo.md#injectors)). Loading a store runs its
code. No MCP edit changes `store/values/dynamic` or a `store/bin/NAME`
program ([Edit permissions](docs/mcp.md#what-an-edit-can-change)). Report a way
past that rule, or any other way to make `memo` run a program that no
configured store names.

The launcher of the plugin guards against the network and against a
malformed manifest: it runs only a download whose SHA-256 the plugin pins.
It trusts its data directory and the directory of the plugin as any tool
trusts its cache, and does not guard against other users of the machine who
may write there ([Launcher cache](docs/install.md#the-launcher-cannot-write-or-run-its-cached-copy)).
