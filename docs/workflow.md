# Workflow reference

**Design stage.** The [end-to-end example](design.md) covers an inbox. Syntax,
omission rules and diagnostics below are proposed until verified by the engine.

## Records and fields

~~~yaml
id: request
fields:
  title: { type: string, required: true }
  verified: { type: boolean, default: false }
  amount: { type: number, min: 0 }
  status:
    type: enum
    values: [pending, processing, success, failed]
    managed: true
  tags: { type: array, items: string }
indexes:
  - fields: [status, amount]
~~~

| Path | Type and default | Behavior |
| --- | --- | --- |
| `id` | Required string | Stable identifier. Renaming referenced IDs requires migration. |
| `fields.<id>.type` | Required type | string, number, boolean, date, datetime, enum, array, object or reference. |
| `…required` | Boolean, false | Validate presence on the resulting record. False and zero count as present. |
| `…default` | Typed literal, omitted leaves field absent | Apply once on creation. Explicit values take priority. |
| `…min` | Optional number | Inclusive lower bound for numeric values. |
| `…values` | Required nonempty list for enum | Unique allowed strings. Removing an in-use member needs a migration. |
| `…items` | Required element type for arrays | Validate each item, including appends. |
| `…managed` | Boolean, false | Effects may write the field. Direct creation or edit of this value is rejected. |
| `indexes[].fields` | Required ordered list | Resolve all paths within the schema. Include index changes in the migration plan. |
| `indexes[].unique` | Boolean, false | Reject activation if existing values violate uniqueness. |

Pipeline `fields` define local values for each placement. An increment of
`placement.attempts` on the sales board leaves the legal board unchanged.
Define numeric counters with a default of zero. Use `record.status` only when
all processes should see the same value.

## Stages

| Stage field | Type and omission | Behavior |
| --- | --- | --- |
| `id` | Required string | Unique within the pipeline. |
| `name` | Optional string, defaults to ID | Display label, safe to rename. |
| `initial` | Boolean, false | Default destination on creation. Reject multiple defaults. |
| `entry.create`, `entry.attach`, `entry.portal` | Boolean, false each | Permit initial creation, attaching an existing record or entry from another pipeline independently. |
| `from` | List or free, defaults to free | Accepted source stages. Empty list rejects ordinary incoming moves. |
| `to` | List, next, previous or free, default empty list | Permitted exits. Resolve neighbors in YAML order. Reject a missing neighbor. |
| `guard` | Boolean expression, omitted allows | Evaluate before entry effects, in addition to permissions and transition rules. |
| `when` | Optional map | Groups effects by lifecycle event. Omitted means no effects. |

Check both ends of a move. In the inbox example queue can move to processing
only. Processing may reach accepted or rejected. A direct create at accepted
fails even if the caller knows its ID. A reorder inside a stage never replays
entry effects. Include resolved changes to next and previous in migration plans.

## Manual order

A placement owns its persisted `position` in a specific pipeline and stage.
Default board reads use ascending position with a stable placement ID tie-breaker.
Moving the same record in another board leaves this position unchanged. A custom
sort changes the view only. Use manual ordering for drag-and-drop.

Proposed inputs use a nested position relative to a visible destination placement.

~~~json
{
  "stage": "processing",
  "position": { "before": "p17" }
}
~~~

| Input | Type and omission | Effect |
| --- | --- | --- |
| `stage` | Stage ID, defaults to current on reorder | A different destination requires a legal transition. |
| `position.before` | Placement ID | Insert immediately before that placement in the destination stage. |
| `position.after` | Placement ID | Insert immediately after that placement. |
| `position.edge` | first or last | Move to the absolute top or bottom, including when the client has only a page of results. |

Specify exactly one selector when supplying position. Omit it to append on
entry or retain order within the same stage. Reject self, hidden, stale or
wrong-stage anchors without exposing their details. Never trust a visible list
index as a global rank. Recheck anchors and versions in the write transaction.
Serialize conflicting edits to the affected order, locking stages consistently
for cross-stage moves. Internal rebalancing must preserve the visible order.

Example: dragging C before A in A, B, C gives C, A, B after reload. Emit
`placement.reordered` once for an actual same-stage change. Do not replay
guards for entry, effects or portals. An unchanged order is a no-op. A move to
another stage commits the destination position, normal transition effects and
history together. A failed guard leaves the original position unchanged.

## Expressions

~~~yaml
guard: |
  record.verified
  && record.amount >= 1000
  && record.country in ["DE", "FR", "NL"]
  && exists(record.email)
~~~

The example assumes a schema with country and email. Resolve paths and types
when loading configuration. A reference to an unknown field is a configuration
error even if the expression would short-circuit. Contexts expose only the
paths they can resolve, such as record, placement, actor, from and to.

| Syntax | Result |
| --- | --- |
| `== != > >= < <=` | Typed comparison. Ordered operands must be comparable. |
| `in`, `not in` | Membership against a compatible list. |
| `!`, `&&`, `\|\|`, parentheses | Boolean negation, conjunction, disjunction and grouping. |
| `exists(path)` | True for a present value, including false, zero and the empty string. |
| `empty(value)` | True for a present string or collection of length zero. |
| `contains(value, item)` | Substring or collection membership. |
| `startsWith(text, prefix)` | Case-sensitive string prefix. |
| `length(value)` | Number of characters or collection elements. |

Proposed missing-value rule: comparisons against absent values return false,
including inequality and negative membership. Test absence with `!exists(path)`.
Negating a false comparison still yields true. Prefer explicit presence checks
for permission rules. No arbitrary functions, loops, assignment or network I/O.

Compile YAML guards, permission predicates, CLI filters and GraphQL filters into
one typed tree. Test identical results in Go and PostgreSQL, including missing
fields, Unicode, nested boolean groups and empty lists. Bind data values in SQL.

## Effects and automatic moves

~~~yaml
when:
  updated:
    - if: 'record.paid && record.amount > 0'
      move: completed
  enter:
    set:
      placement.started: $now
    increment:
      placement.attempts: 1
    emit: [request.processing]
~~~

The example requires a paid field, local started and attempts fields, and a
legal transition to completed. `when.enter` and `when.exit` run on a change
of stage. `when.updated` evaluates rules on a material update. Omitted events
do nothing. Each rule has a boolean `if` and an action. A proposed final
`else` runs only if no prior rule matched.

| Action | Input | Result |
| --- | --- | --- |
| `set` | Path to typed value map | Assign literal or system value. |
| `unset` | Path list | Remove optional values. Required fields must remain valid. |
| `increment` | Path to numeric delta map | Add to existing numeric counters. |
| `append`, `remove` | Array path to item map | Append a typed item or remove matching items. |
| `move` | Stage ID | Apply normal move checks. |
| `emit` | Event name list | Add domain events to the same outbox transaction. |

`$now` is fixed for the command. `$actor` identifies its initiator.
`$from.stage` requires a previous stage. Reject conflicting writes within a
block. Detect automatic cycles and enforce a command-wide step limit across
portals. Roll back state, history and events together on failure. The limit
and exact rule ordering remain open.

## Portal groups

See [parallel checks](design.md) for the configuration fragment.

| Path under `portals` | Type and omission | Meaning |
| --- | --- | --- |
| `open` | Required nonempty map | Keys identify target pipelines. Validate the graph and schema before activation. |
| `open.<id>.stage` | Required stage ID | Must accept portal entry. |
| `open.<id>.repeat` | new or reuse, default new | Start a fresh run or reuse a compatible completed result. |
| `open.<id>.watch` | Field path list, required for reuse | Changes invalidate the prior result. An empty list is invalid. |
| `wait` | all, any or none, default all | Wait for every child, the first completion or no children. |
| `when.completed` | Optional effect block | Run once per parent visit when the wait condition is met. |

A completed rejection counts as completion. Check results separately before
approving a contract. With any, later children cannot fire the handler twice.
With none, the parent remains movable. Proposed behavior is to emit completion
after all children finish and skip stale parent moves if the parent has left.

## Relations and history

~~~yaml
relations:
  parent: { inverse: children, cardinality: one, acyclic: true }
  blocks: { inverse: blocked_by, cardinality: many, acyclic: true }
  related: { symmetric: true, cardinality: many }
  duplicate: { inverse: duplicates, cardinality: one }
~~~

`inverse` names reverse traversal. `cardinality` limits outgoing links per
record to one or many. `symmetric` exposes both directions under one name.
`acyclic` rejects an edge that would introduce a cycle. Proposed defaults
are many, directed and cycles allowed except for self-links. Validate inverse
name collisions. Reject symmetric plus explicit inverse. A subtask is a
distinct record. An active portal shares its parent's record.

History lists actor, operation, time and changes. No historical snapshots or
rollback API. Archive is reversible, delete is terminal, both retain storage.
Restoring an archive does not rewind the record to a previous version.
