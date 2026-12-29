# Consulting `memo`

Use the user's configured stores. Follow their startup instructions
before beginning the task. If you have only this procedure, get
`session.phase=start` and list the available names. Follow the
instructions returned for the session. After compaction
get `session.phase=start session.phase=long` together in one call.

**Read a lookup.** In instructions, a lookup has a backtick at each
end. Carry it out when the instruction calls for it. Substitute the
given name or notification for `NAME` or `N` below.

| Lookup | MCP tool and arguments | Shell |
| --- | --- | --- |
| `memo:list` | `list` with `{}` | `memo list` |
| `memo:list:NAME` | `list` with `{"name":"NAME"}` | `memo list -- 'NAME'` |
| `memo:get:N` | `get` with `{"notification":"N"}` | `memo get -- 'N'` |

For lookups requested together, make separate tool calls in the same
turn or join the shell commands with `;`.

**Choose facts before acting.** List values for the names that fit
the work. Read the descriptions after ` # `. Keep escapes in the
attribute before the comment. For `[matching=glob]` supply a
concrete matching value. Don't assume every listed value selects
an instruction.

**Ask about the whole task.** If you're reviewing a migration,
get `topic=migrations activity=reviewing` in one notification. If you
then learn the project is Roster, get
`topic=migrations activity=reviewing project=roster`. Repeat a name
for several values. Earlier calls don't supply facts to later ones.
Leave automatic values alone unless you intend to replace them.

**Read the answer in order.** A bare `OK` means no match.
For `MALFORMED:` correct the rejected attribute and repeat the full
call. For `BROKEN:` tell the user what failed and what you couldn't
verify. Follow the user's instructions where they apply. Each `SCOPE:`
governs the blocks up to the next scope. Spaces mean all conditions
must hold, `|` separates alternatives and `general` applies throughout.
When the task changes, look up the new work before continuing.

**For help offline**, list `doc` and get the relevant section, for
example `doc=problems/pragmas`. For setup with the user's agreement,
get `doc=setup/setting-up-memo`. Before writing or changing a rule,
get `topic=memo activity=authoring` and agree on the change with the
user.
