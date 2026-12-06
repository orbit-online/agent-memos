# Security

## Reporting

Report a vulnerability through **Report a vulnerability** on the Security tab
of this repository. Don't open a public issue for it.

## Trust model

A store can carry injector programs, which `memo` runs on a lookup and on
`memo check` ([Injectors](spec/memo.md#injectors)). Loading a store runs its
code. No MCP edit changes `store/values/dynamic` or a `store/bin/NAME`
program ([Editing stores](docs/mcp.md#editing-stores), rule 3). Report a way
past that rule, or any other way to make `memo` run a program that no
configured store names.
