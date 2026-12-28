# Events

Use a trusted host with [database revision 4](migrations.md#engine-revision-4).
The event stream contains business data. The database role can read the entire
stream. Filters select events and do not grant or restrict user permissions.

## Replay

~~~go
page, err := app.Events(ctx, flow.Filter{
    Name: "stage.*", Board: "sales", Stage: "processing",
}, after, 100)
~~~

Pass a nonnegative flow.Cursor. Zero starts at the beginning. The result is
strictly after the supplied cursor in ascending order. Limit defaults to 100
when zero and accepts 1 through 1000. An empty result means no matches.
Save the cursor of the last processed event. Cursors can have gaps after filtering.

Name is required. Use an exact dotted name, a prefix ending in .* or *.
A prefix matches all its descendants. Optional Record, Board, Stage,
Placement and Visit restrict results by exact equality. All conditions apply
together. Omitted filters match any value. Legacy events lack placement context.

| Event field | Type and meaning |
| --- | --- |
| ID | Stable event UUID. Deduplicate retries with this value. |
| Cursor | Instance-wide integer for replay. |
| Name | System or YAML domain name. |
| Operation, Ordinal | History UUID and one-based position in this command. |
| Record, Version | Shared record UUID and committed version. |
| Actor, Created | PostgreSQL role and transaction timestamp. Use Cursor for ordering. |
| Board, Stage, Placement | Optional board and stage keys and placement UUID at emission. |
| Visit | Optional portal group UUID for opening, reuse and completion events. |
| Payload | Operation change object shared by its events. May contain fields, before/after values and nested portal activity. Numbers decode as json.Number. |

## Current catalog

- record.created, record.updated, record.archived, record.restored, record.deleted
- placement.created, placement.moved, placement.reordered, placement.completed
- stage.exited, stage.entered
- portal.opened, portal.reused, portal.completed
- Names declared in [emit](actions.md), for example contract.reviewed

Record edits and lifecycle changes have no board. Stage exit and exit effects
use the old location. Movement, entry and entry effects use the destination.
Opening identifies the child board. Group completion identifies the parent.
A rejected command or unchanged reorder emits nothing. The stream retains
events indefinitely. There is no automatic retention or public endpoint yet.
