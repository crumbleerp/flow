# Events

Use [database revision 10](migrations.md#engine-revision-10). The trusted host
and admin can read the full stream. Filters narrow the stream within the
[session permissions](access.md). A restricted session must have both view
and events on a currently visible active placement matching the event board.
For record-wide events any such placement suffices. Archived and deleted
records are hidden. Replay uses current visibility and fills the page after
authorization. Restricted payloads are empty objects except for field.changed,
which includes only the readable field name. Read current values with Get.

Scoped subscriptions check the session at registration, on idle polls and
before each delivery attempt. Named cursors are isolated by key UUID, so
rotation preserves progress. Invisible rows are skipped. New grants do not
rewind a consumer. Use a new consumer for a fresh replay. Losing permission
to the stream or key invalidation stops the listener after retry handling.
Handlers already running can finish.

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
| Payload | Operation change object, except for field.changed below. May contain fields, before/after values and nested portal activity. Numbers decode as json.Number. |

## Current catalog

- record.created, record.updated, record.archived, record.restored, record.deleted
- field.changed
- placement.created, placement.moved, placement.reordered, placement.completed
- stage.exited, stage.entered
- portal.opened, portal.reused, portal.completed
- Names declared in [emit](actions.md), for example contract.reviewed

Record edits and lifecycle changes have no board. Stage exit and exit effects
use the old location. Movement, entry and entry effects use the destination.
Opening identifies the child board. Group completion identifies the parent.
A rejected command or unchanged reorder emits nothing. The stream retains
events indefinitely. There is no automatic retention or public endpoint yet.

## Shared field changes

Use `flow.Filter{Name: "field.changed", Field: "status"}` to follow a single
shared field. Field is an optional string key. Empty matches all fields.
An invalid key fails validation. The filter excludes other event types.
Field changes belong to the record and have no board, stage or placement.

Each command on an existing record emits one event per changed top-level
field, sorted by key after all other events. The payload contains the key
and its values before and after the entire command, including automated moves.

~~~json
{"field":"status","before":"pending","after":"processing"}
~~~

Missing values appear as null. Assigning the same value or reverting a change
within the command emits no field event. Initial fields belong to record.created.

## Live handlers

~~~go
sub, err := app.On(ctx, "contract.reviewed", func(ctx context.Context, e flow.Event) error {
    return notify(ctx, e.ID, e.Record)
})
if err != nil {
    return err
}
defer sub.Close()
return sub.Wait()
~~~

On registers synchronously and follows new matching commits. Each handler
runs serially in its own subscription goroutine outside the write transaction.
Use the supplied context and return nil to acknowledge. A handler can read
or write through the same app. Avoid triggering a loop with its own writes.
Use Wait to observe a terminal error. Cancel the context to stop from inside
a handler. Call Close from outside the handler as it waits for shutdown.
App.Close cancels all subscriptions and waits for cooperative handlers.

## Durable handlers

~~~go
start := flow.Cursor(0)
sub, err := app.Subscribe(ctx, flow.Subscribe{
    Consumer: "billing",
    Filter: flow.Filter{Name: "stage.entered", Board: "sales", Stage: "accepted"},
    After: &start,
    Attempts: 5,
}, handle)
~~~

| Option | Type and default | Behavior |
| --- | --- | --- |
| Filter | Required flow.Filter | Same matching rules as replay. |
| Consumer | Optional string, empty for ephemeral | Stable name, 1–128 ASCII characters starting with a letter or digit, then letters, digits, dots, dashes or underscores. |
| After | Optional *flow.Cursor, default current tail | Initial exclusive position. Use a pointer to zero for full replay. Negative or future cursors fail. An existing consumer resumes at its own saved cursor. |
| Attempts | Integer, zero selects 4 | 1–100 total calls per event. Backoff starts at 100 ms, doubles up to 5 s. |

A named consumer has one active owner. A second owner gets ErrConsumerBusy.
Changing a saved filter returns ErrConsumerFilter. Choose another name to
replay independently. A handler error blocks only its subscription. After
the last attempt Wait returns an error wrapping the cause. Reopen the same
consumer to retry from its last acknowledgement. A disconnect also stops
the listener. The host is responsible for restarting it.

Delivery is at least once for durable consumers. A crash between an external
effect and saving its cursor can repeat the effect. Deduplicate by event ID.
Use a separate consumer per independent integration. Each subscription
uses one dedicated PostgreSQL session outside the application pool. Use a
direct or session-pooled connection. PostgreSQL LISTEN wakes readers.
Notifications carry no data. The committed outbox is polled at least every
five seconds when idle to recover missed notifications.

## Credential audit

The host and admin also see key.created, key.rotated, key.revoked and
identity.granted (explicit grants and login assignments). Record is empty and Version is zero.
Payload contains the key UUID or subject UUID and, for creation and grants,
the role names. The actor is the issuer UUID for delegated login and the
database role for host operations. No secret, digest, external subject or
profile is included. Repeated revocation is idempotent. Expiry is evaluated
on use and has no timer event. A login that adds roles explicitly emits both key.created and
identity.granted in one transaction.

## Relations

Each link emits relation.created once. Unlink and terminal record deletion
emit relation.deleted once per retired edge. Event.Relation holds the UUID,
Record is the canonical source, Version is zero. Filtering by record matches
either endpoint. The payload contains id, kind, source and target. Restricted
sessions must currently have view and events together on each endpoint.
Archived and deleted endpoints hide these events from restricted sessions.

## Discussion events

See [thread events](discussion.md#grants-and-events). Comment and thread
changes have their own history target and an optional comment UUID in the
envelope. Record filters include placement and record discussions.

## Attachments

attachment.created and attachment.deleted carry the attachment UUID in
Event.Attachment. The payload contains only scope and target. Card events
require view, files and events on the same active placement. No signed
URLs, filenames, credentials or object paths are persisted in events.

## Migration events

An explicit [transition](migrations.md#transition-files) emits one record-wide
`record.migrated` per changed record in the same transaction. Its version is
the resulting record version. The trusted payload contains integer `from`
and `to` configuration revisions and a `steps` array of affected field paths
(`rename` and `to`, or `fill`) or stage mappings (`board`, `from`, `to`).
It excludes literal values. Reload the record on receipt. Normal movement
and field events are not synthesized for bulk migrations.
