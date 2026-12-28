# Flow design

This is the target design. Examples describe candidate syntax. See the
[foundation decisions](foundation.md) for storage and delivery order.

## Agreed boundaries

One instance serves one tenant. An external application authenticates a person.
Flow owns roles, grants, user API keys and authorization. PostgreSQL persists
data, applied configuration, history and the event outbox. A single Go engine
serves GraphQL, CLI (including docker exec) and embedded users.

YAML defines record types, pipelines, stages, transitions, portals, effects,
roles and indexes. The active version drives typed GraphQL introspection.
The shared query builder supports compound predicates, typed comparisons,
relations, sorting and cursor pagination. Keep separate schema and data migration
histories. Reject activation when a migration cannot preserve data or active
placements. Validate the proposed version again under the migration lock.

## Access

[Access and delegation](access.md) defines the single-issuer default, optional
service profiles, immutable admin role, identity profiles, role inheritance, SQL predicates and key lifecycle. A second
integration shares the same records and pipelines. Flow owns all permissions.

## State and transitions

Records share fields across pipelines. Each placement owns its stage, order
and local fields. Persist [manual order](workflow.md#manual-order) per stage. Keep one active placement per record and pipeline. Preserve
completed placements outside active lists. Use an explicit entry policy for
creation, joining a pipeline and portals. Both source exit and destination entry rules
must allow ordinary moves. Resolve next by YAML stage order during validation.

~~~yaml
stages:
  - id: queue
    initial: true
    entry: { create: true }
    from: []
    to: next

  - id: processing
    from: [queue]
    to: [accepted, rejected]
    when:
      enter:
        set:
          record.status: processing
          placement.started: $now
        increment:
          placement.attempts: 1

  - id: accepted
    from: [processing]
    to: []
    guard: 'record.verified && record.amount > 0'
    when:
      enter:
        set:
          record.status: success
          placement.finished: $now
        emit: [request.accepted]

  - id: rejected
    from: [processing]
    to: []
    when:
      enter:
        set:
          record.status: failed
~~~

[Workflow reference](workflow.md) covers expressions, local fields, actions and
automatic transitions. Use one typed predicate tree for Go evaluation and SQL.
Reject automatic cycles and bound the whole command, including portal effects.

## Portals

Opening a portal places the same record into another pipeline. No field mapping
or copying. Check schema compatibility and reject cycles before activation.
Check active placement conflicts at runtime. Lock parent movement independently
of shared field edits. A parent can itself have a parent.

Example of a stage with two parallel checks.

~~~yaml
id: contract
to: [won, lost]
portals:
  wait: all
  open:
    legal:
      stage: incoming
      repeat: new
    security:
      stage: review
      repeat: reuse
      watch: [record.document]
  when:
    completed:
      emit: [contract.reviewed]
~~~

The keys under open are target pipeline IDs. A group belongs
to a specific visit to the parent stage. Only blocking children participate in
all or any. Completion and approval are separate concepts. For any the first
completed child unlocks the parent once. Remaining children may finish but
cannot trigger that visit again. For all collect the outcomes of every blocking
child. Do not auto-approve a parent based solely on completion.

Repeat new starts another run. Reuse requires a prior completed run of the same
portal for the same record and compatible config and input values. Define the
relevant input fields explicitly or default to new. A final child stage may
provide a named outcome for conditional parent movement. Validate automatic
moves through the engine and bound automatic chains within a command.

## Lifecycle and relations

Archive and delete retain the record. Archive allows restore. Delete is terminal
through every adapter, including imports and external ID upserts. Exclude both
from ordinary reads. Proposed archive behavior freezes active placements and
restores them together after validation. Delete closes active placements and
prevents late portal results from mutating the record. Keep history intact.

Subtasks are separate records. Model directed parent/child and blocks/blocked_by
relations and symmetric related links. Reject self-links and hierarchy cycles.
A placement parent belongs to the same record. A task parent links two records.

History records changes only. There is no point-in-time read or version restore.
Versions protect concurrent writes. [Discussion](discussion.md) covers nested
comments at instance, service, record and placement scope. [Attachments](attachments.md)
can belong directly to a record or to a message. The optional S3 adapter ships
in the Flow image. A comment is never required to attach a file to a record.

## Events and atomicity

The event catalog covers record, field, placement, stage, pipeline, portal,
relation, comment, thread, attachment, configuration, migration and API key changes. Support exact,
domain wildcard and global subscriptions, contextual filters and custom events.
Expose GraphQL subscriptions and durable replay by cursor. Avoid emitting secrets.

Lock affected state and check expected versions, authorization, guards and
hooks. Apply the move, nested effects and portal changes, validate the result
and append history and outbox in one transaction. Roll back the full command
on failure. Use idempotency keys, operation IDs, event IDs and per-record order.
After commit, deliver at least once. Consumers deduplicate retries by event ID.

## TypeScript and Nuxt

The [client reference](clients.md) separates TypeScript runtime validation from
Nuxt type generation. Only the Nuxt module writes build-time declarations.
