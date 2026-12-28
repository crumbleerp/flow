# Flow documentation

**Foundation.** The configuration reference covers implemented features.
Design pages describe the planned engine and adapters. No SDK is released.

| Start here | What you can learn |
| --- | --- |
| [CLI](cli.md) | Build, validate, plan and apply |
| [End-to-end checks](testing.md) | Run the packaged CLI and server against isolated databases |
| [Distribution](releases.md) | Versioned archives and non-root Docker images |
| [GraphQL](graphql.md) | Authenticated HTTP, introspection, typed queries and mutations |
| [Records](records.md) | Embedded creation, applied defaults and active placements |
| [Relations](relations.md) | Subtasks, dependencies and custom link kinds |
| [Expressions](expressions.md) | Typed predicates, operator precedence and missing values |
| [Actions](actions.md) | Stage entry, exit, assignments and domain events |
| [Events](events.md) | Outbox catalog, filtered replay and durable subscriptions |
| [Portals](portals.md) | Nested placement groups, waits, completion and result reuse |
| [Configuration](configuration.md) | Implemented YAML fields, defaults and validation |
| [Migrations](migrations.md) | PostgreSQL layout, locking, field renames, backfills and stage transfers |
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
`roles.<role>.boards.<id>` use angle brackets for user-defined keys. Quote
`"*"` in YAML. Examples use lowercase string IDs consistently across adapters.
The [contributor guide](../AGENTS.md) defines the documentation and test checks
for each change.
