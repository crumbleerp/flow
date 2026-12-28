# Flow documentation

**Design stage.** These pages describe the intended contract. No server, CLI or
SDK is released. Examples are proposed syntax. Tables give proposed defaults
unless explicitly marked as agreed. Each feature will acquire runnable examples
and implementation status as it ships.

| Start here | What you can learn |
| --- | --- |
| [Foundation](foundation.md) | Storage, identifiers, migrations and implementation order |
| [Brand](brand.md) | Approved Flow logo and symbol assets |
| [Design](design.md) | How one record participates in independent processes and how a command commits |
| [Access](access.md) | Single application setup, built-in admin, optional services, identity, roles and row-level access |
| [Workflows](workflow.md) | Persistent card order, entry rules, effects, expressions, portals, relations and history |
| [Discussion](discussion.md) | Four chat scopes, replies, reactions and mentions |
| [Attachments](attachments.md) | Card files, message media, S3 setup, permissions and cleanup |
| [Clients](clients.md) | GraphQL, CLI filters, TypeScript operations, Nuxt type generation and events |

## Reading the examples

A record is the shared business object. A placement is its progress and local
data in one pipeline. A stage belongs to that pipeline. A portal creates a
placement for the same record in another pipeline. A subtask has its own record
ID. A reply has its own comment ID and inherits its thread’s scope. A record can hold files without a thread.

Examples are fragments unless stated otherwise. Field paths such as
`roles.<role>.pipelines.<id>` use angle brackets for user-defined keys. Quote
`"*"` in YAML. Examples use lowercase string IDs consistently across adapters.
The [contributor guide](../AGENTS.md) defines the documentation and test checks
for each change.
