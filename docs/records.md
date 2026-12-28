# Embedded records

Import `github.com/crumbleerp/flow` as `flow`. The root package exports
the public types and errors. Implementation details live in internal/engine.

The original host has database-level privileges and uses the PostgreSQL role
for audit. Use [app.WithKey](access.md) per request to enforce role, row
and field permissions and record the acting identity UUID.

Apply the [sales example](cli.md) first. Use the applied revision even if the
local YAML has changed. One App owns a concurrency-safe connection pool.

~~~go
app, err := flow.Open(ctx, databaseURL)
if err != nil {
    return err
}
defer app.Close()

lead, err := app.Records("sales").Create(ctx, flow.Create{
    Fields: flow.Fields{"name": "Alex", "email": "alex@example.org"},
})
if err != nil {
    return err
}
saved, err := app.Get(ctx, lead.ID)
~~~

## Contract

| Field | Type and default | Meaning |
| --- | --- | --- |
| Records(board) | Required board key | Select the applied board and its shared schema. |
| Create.Stage | String, omitted uses initial | Requires entry.create even for explicit stages. An absent default without a stage fails with ErrEntry. |
| Create.Fields | Map, empty | Bare field names and typed Go values. Unknown, null and managed inputs fail. Use strings for timestamps and UUIDs, []any for arrays, map[string]any for objects. |
| Record.ID | flow.ID | PostgreSQL UUIDv7 shared by all placements. |
| Record.Schema | String | Applied schema key. |
| Record.Version | int64, starts at 1 | Optimistic concurrency token. |
| Record.Fields | Map | Persisted values. Numbers read as json.Number. Absent optional fields are omitted. |
| Record.Placements | List | Active placements in board order. Each has a UUIDv7 ID, Board, Stage and opaque decimal Position string. |

Creation applies defaults, checks direct inputs, applies entry assignments,
then checks required fields. False and zero are present. A duplicate unique
value returns ErrConflict. For example, a direct sales creation at accepted
returns ErrEntry. Inspect schema.Error with errors.As for invalid field paths.
Get excludes archived and deleted records. Missing records return ErrMissing.

The transaction creates both record rows, appends a placement and stores
history with ordered record.created, placement.created and stage.entered events.
A failed write rolls back the entire command. See [events](events.md) for delivery.

## Moving a placement

~~~go
working, err := app.Records("sales").Move(ctx, lead.ID, flow.Move{
    Version: lead.Version,
    Stage: "processing",
})
~~~

Supply a record ID, its current Version (required int64) and a destination
Stage (board-local string). A stale version returns ErrConflict. The source
must permit the destination in to and the destination must accept the source
in from. A direct queue to accepted move returns ErrTransition. The same
placement ID moves to the end of processing. Its entry assignment sets
status to processing. Changes, the version increment and stage.exited,
placement.moved and stage.entered events commit together. Concurrent
decisions with one expected version cannot both succeed.

## Manual order

Use Move with the current Version. Omit Stage or repeat the current stage
to reorder only. Supply at most one selector in Move.Position.

| Field | Type | Destination |
| --- | --- | --- |
| Before | flow.ID | Immediately before this placement ID |
| After | flow.ID | Immediately after this placement ID |
| Edge | String | first or last across the whole stage |

~~~go
_, err := app.Records("sales").Move(ctx, lead.ID, flow.Move{
    Version: lead.Version,
    Position: flow.Position{Before: other.Placements[0].ID},
})
~~~

An empty position preserves current order or appends on a stage change.
A missing, self or wrong-stage anchor fails. Board writes serialize under
a transaction lock. Numeric midpoint ranks allow insertion between neighbors.
An unchanged order retains the version. A changed order emits only
placement.reordered. Neither case replays entry assignments. A cross-stage
move uses the destination order and normal stage effects in one transaction.

## Board reads

Records.List(ctx, flow.List{}) returns active records in stage declaration
order then numeric position order. Stage is an optional string filter.
Limit is an integer, zero selects 100, valid explicit sizes are 1 through
1000. Each result includes just the requested placement. Use Get to see all.
Use the query builder below to filter or change the view order.

## Editing shared fields

Call app.Edit(ctx, id, flow.Edit{Version: record.Version, Fields: patch}).
Version is required. Fields must be a nonempty map. An omitted key keeps
its value. Pass nil to clear an optional field. A clear does not reapply
creation defaults. Zero, false and empty text are explicit values. Managed,
required clears and unknown fields fail without changing the version.
An accepted patch increments the version and logs record.updated.

CLI example with an optional email and a boolean flag

~~~sh
flow records edit "$id" --version 2 --set email=null --set verified=false
~~~

## Lifecycle

Archive, Restore and Delete take (ctx, recordID, expectedVersion). Each
returns State with ID, the new Version and Status (archived, active or deleted).
Save the version returned by Archive to restore later. Stale requests fail
with ErrConflict. Repeating archive or restoring an active record returns ErrState.

Archive hides the record and reserves its placement positions. Hidden
placements cannot serve as anchors. Restore checks the applied boards and
stages and thaws the same placements without entry effects. Delete accepts
active or archived records and closes their placements. Both soft states
retain business values, unique keys and history. Deleted records are
terminal. Reads and subsequent changes including restore return ErrMissing.
Events are record.archived, record.restored and record.deleted respectively.

## One record on two boards

Apply [parallel.yaml](../examples/sales/parallel.yaml) after the sales example.
Use app.Records("review").Attach(ctx, id, flow.Attach{Stage: "incoming", Version: 1})
with the current record version. Both fields are required. Only a matching
schema and entry.attach permit this command. A second active placement on the
same board returns ErrConflict. The new placement appends to the stage and
runs its entry assignments. The placement.created and stage.entered events
share the new record version. No automatic parent lock is created.

Move review to checked. Both boards now see verified=true on the same ID.
The sales placement keeps its stage and position.

## Query builder

~~~go
base := app.Records("sales").Query().Stage("queue").Where("record.verified")
high, err := base.Where("record.amount >= 5000").OrderBy("-amount").Limit(10).Get(ctx)
~~~

Each call returns a new query. The base query keeps its original filter and
manual order. Get compiles against the current revision, then PostgreSQL
filters and sorts before applying the limit. The equivalent List options are
Where and Order, both optional string slices. Each Where adds a required
[condition](expressions.md) with AND. Use parentheses and || within an
expression for alternatives. Maximum 32 predicates. Empty predicates fail.

Each OrderBy adds a scalar key, ascending by default. Prefix with a minus
for descending. Nulls sort last. Ties use stage order, numeric position and
placement ID. Unknown keys, arrays, objects, duplicates and more than 16
sort keys fail. Sorting never changes the stored placement order.

## Board scope

Use `app.Records("sales").Get(ctx, id)` or `.Edit(ctx, id, patch)` to require
an active, visible placement on sales. Edit checks grants only on that board.
Both return just that placement and its readable fields. Missing or hidden
placements yield ErrMissing. Call `.Scoped()` before Create, Attach or Move
to require the same projection on return. A missing result rolls back the
write. The ordinary host-level Get and Edit retain their cross-board behavior.

`app.Catalog(ctx)` returns the current Revision, Admin and Events capabilities
and the map of potentially visible Boards. Each board contains its Schema key,
ordered Stages, allowed Actions and View, Create and Edit field maps. These are
upper bounds for introspection. Row predicates run again on the actual data.

Catalog boards also report Portals, true when any stage opens a portal.
A scoped move completing a portal returns the final placement of that run
even though active reads no longer include it. Row permissions still apply.

Create.Parent accepts an optional parent record UUID. Catalog.Relations lists
forward and reverse relation names when at least one board is visible.
See [subtasks and traversal](relations.md) for permission checks and examples.
