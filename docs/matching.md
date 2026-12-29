# How memo chooses instructions

The agent can discover `activity=reviewing` before it knows what it's
going to review. Asking for that activity alone might then return no
instructions at all. The difference comes from the questions `list`
and `get` answer.

## Why list can show a value that gets no result

A filter such as `topic=migrations activity=reviewing` describes a
situation. A **notification** is the set of facts in one call. Some come
from the caller. Stores can supply others automatically, a process called
**injection**.

`list` considers filters that could still match given the injected facts.
It shows the terms those filters mention. If a filter requires Windows
and the stores have already identified the system as Linux, that filter
contributes nothing to the listing.

`get` evaluates the facts it has now. If the agent supplies only
`activity=reviewing`, the migration filter still needs a topic. It
doesn't matter whether an earlier call supplied one. The agent needs to
put both facts in one notification.

A value in a listing can even be something a filter rules out. See
[`memo list`](cli.md#memo-list) for an example.

## What changes when you add a fact

Consider the three instructions in the [team example](sharing.md).
Their filters ask different questions about the same work.

| Facts supplied together | Instructions selected |
| --- | --- |
| `topic=migrations` | Name the tables and columns |
| `topic=migrations activity=reviewing` | Name them and check rollback |
| `topic=migrations project=roster` | Name them and check the profile query |
| `topic=migrations activity=reviewing project=roster` | All three |

A filter can ignore facts it doesn't mention. That's why adding the
project leaves the review reminder in place. Every condition in one
filter must hold. If a memo has several filters, any one can select
it. Matching two of them still delivers the memo once.

There's a subtlety when a name occurs twice in the call. Suppose a task
involves both planning and reviewing. The agent can pass
`activity=planning activity=reviewing`. Each filter can use either
activity, but all its conditions on that name must work with the same
choice. Even `activity!=reviewing` can match here, because planning
qualifies. With no activity at all, that condition fails.

## What a scope tells you

A `SCOPE:` line applies to the blocks below it up to the next scope.
`general` applies throughout the work. Read spaces as “and” and
`|` as “or”. The label describes where to apply the text. A review
rule can remain visible in the conversation long after the review ends.

A scope can mention a fact the agent never typed. For example, a program
can discover `project=roster` and the profile reminder can arrive under
`SCOPE: topic=migrations project=roster`.

A static value also affects matching, but its condition drops out of
the scope when that value supplies the fact. A program can request the
same treatment with `UNSCOPED:`. A rule whose conditions are all hidden
appears under `general`. To reconstruct a surprising answer, look at
both the call and [the injected facts](customise.md).

## How stores combine

Your personal summary and the team's rollback reminder can both apply.
Giving a personal memo the same slug as a team memo doesn't replace
the team's instruction. Each slug belongs to its own store. To leave
out one rule, [exclude it by slug](sharing.md#skip-one-shared-rule).

The name in `store/properties` identifies the whole store. If you load
two files with that same name, the later store replaces the earlier
one and `memo` reports `duplicate-store`. This often happens when a
local copy of a built-in store is loaded alongside the original.

If a store imports another by name, both still need to be loaded.
The import lets a memo refer to one in the other store. It doesn't
tell `memo` where to find the file.

Attribute definitions behave differently. The last store that declares
a type for `project` supplies its type and all its injected values.
Even a later declaration of the same type with no values can make an
earlier injection disappear. This matters when you put
[a project detector](customise.md#detect-the-project-in-a-directory)
in a separate file. Describing a name in `store/docs` alone doesn't
take over its values.

The caller has the final say for each name it supplies. Passing
`project=roster` replaces any automatically supplied project for that
call. It leaves unrelated facts alone. A malformed assignment such as
`project=` can also displace the injected value, leaving no project
and a report.

For the exact rules, see the specification on
[matching](../spec/memo.md#matching) and
[merging stores](../spec/memo.md#merging-stores).
