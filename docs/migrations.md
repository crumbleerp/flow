# PostgreSQL migrations

**Implemented.** Use a dedicated PostgreSQL 18 database with permission to
create schemas. Flow uses native UUIDv7. Keep the flow and data namespaces
under Flow's exclusive control. The planner compares against the recorded
definition. It does not reconcile manual DDL or inspect external drift.

Planning runs in a read-only snapshot. Apply takes a transaction advisory lock
before reading the revision, replans and commits all DDL and the revision
together. Concurrent applications serialize. Reapplying an unchanged
definition writes nothing. A failed unique index rolls back earlier DDL too.
A plan may succeed where actual data violates a new constraint during apply.

## Layout

- `flow.migrations` tracks engine DDL versions separately from ordered
  `flow.revisions` with the compiled definition and timestamp. Configuration
  literals are retained. Never put secrets in defaults or effects.
- `flow.records` stores a UUIDv7 primary key, schema discriminator, write
  version starting at 1, creation and update timestamps and nullable archive
  and deletion timestamps. See [records](records.md) for embedded operations.
- `data.<schema>` uses the shared ID and a generated discriminator. A composite
  foreign key prevents attaching the wrong schema. References point at
  typed rows. Reference constraints are added after all tables exist.
- String, email and enum use text. Number uses numeric, boolean uses boolean,
  date uses date, datetime uses timestamptz, object uses jsonb,
  and reference uses uuid. Arrays use the matching native array type. Required,
  enum membership, minimum, object shape and index uniqueness use database
  constraints. Email syntax and managed writes belong to the application.
  Default literals are stored in the revision for creation, without
  SQL defaults or backfills. Boards are stored as metadata only.

## Allowed changes

Start with an empty database. Add schemas, new boards, optional fields and
append indexes. Existing rows retain null for a new optional field. Removal,
renaming, changes to existing boards, fields or indexes, and adding required
fields to existing schemas stop the migration. Restore the previous definition
to unblock validation of an additive plan. Use [transition files](#transition-files) to opt into
field renames, stage transfers and backfills. Never erase the revision history to bypass a refusal.

## Integration tests

Set `FLOW_TEST_DATABASE_URL` to a test server with CREATEDB permission and
run `go test -count=1 ./internal/migration`. Each run creates and drops a
uniquely named database. Without this variable the integration test skips.

## Engine revision 2

Run migrate apply on a version 1 database even when YAML is unchanged.
The upgrade creates placement, history and outbox storage without duplicating
the configuration revision. Each record may have one unfinished placement
per board. Positions are unique within an active board stage. Completed rows
keep their local data and position. Each record version has one history entry.
Its UUID groups ordered outbox events. See [subscriptions](events.md#durable-handlers) for delivery.

## Engine revision 3

Run migrate apply before opening an older database with the new engine.
This adds visits and branches for portal tracking, preserving active
placements and previously applied definitions. A parent placement has at most
one current visit. Each visit records the exact configuration revision.
Branches reference child placement IDs, watched inputs and completion outcomes.
The upgrade does not open portals retroactively.

## Engine revision 4

Apply before starting event consumers. The upgrade preserves existing outbox
IDs and payloads. Historical rows receive cursors by record ID, version and
ordinal. Commit order across old records cannot be reconstructed. Old rows
have no board, stage, placement or visit metadata. The backfill locks the
outbox while it runs. Plan a maintenance window for a large backlog.

New commands reserve one cursor range in flow.stream immediately before
commit. This serializes the final outbox writes across the instance and
prevents a later cursor becoming visible before an earlier one. Rollback
releases the allocation. Each durable consumer has an independent row in
flow.subscriptions. A global delivered timestamp cannot track multiple readers.

## Engine revision 5

Apply before using identities. The upgrade adds identity profiles and API key
digests. It creates no user or default secret. Existing databases keep their
configuration and history. Planning and applying check for roles referenced by
identities or active keys and service profiles referenced by active issuers.
Clear assignments and revoke dependent keys before removing those definitions.

## Engine revision 6

The history target is now exactly one record, credential or identity. Existing
record operations retain their versions. Access events have no record version.
Upgrade before starting consumers. Previous key operations are not backfilled.

## Engine revision 7

Apply before using [relations](relations.md). This adds flow.relations and
an optional relation target to history. Existing records and field references
are unchanged. A link uses an independent UUIDv7 and retains its history
after removal. Active link uniqueness and the single-parent constraint are
also enforced by partial unique indexes. The migration does not infer links
from existing foreign keys.

## Engine revision 8

Run `flow migrate apply -c flow.yaml` with the current configuration before
starting Flow. This creates threaded comments, per-actor reactions, root
and reply indexes and a comment history target. Existing record versions,
relations and outbox cursors are preserved. No object storage is required.

## Engine revision 9

Run `flow migrate apply -c flow.yaml` even when S3 is disabled. Adds file
reservations, message and card indexes, cleanup state and a history target.
Removing storage disables access without losing metadata. Re-enabling requires
the same S3 configuration while any unpurged object exists. Moving files to
a different location requires an explicit data migration.

## Engine revision 10

Upgrade with the currently installed YAML before running a transition.
This adds a nullable fingerprint to flow.revisions. Existing revisions keep
their IDs and definitions. Applying the same target and the same transition
again is a no-op. A different transition against a stale revision fails,
even for a data-only backfill. PostgreSQL assigns the target revision.
Never assume IDs are consecutive after an aborted transaction.

## Transition files

A transition is a separate, single YAML document loaded by
`config.LoadMigration(path)`. The parser accepts no includes, aliases,
unknown keys, duplicates or nulls. Quote dates and timestamps. The required
integer `from` identifies the installed positive configuration revision,
independent of the engine revision and the YAML format version.
`migrations` is a required nonempty list. Each item contains exactly one
operation. All keys below are required and have no defaults.

~~~yaml
from: 1
migrations:
  - rename: {field: lead.email, to: contact}
  - move: {board: sales, from: processing, to: reviewing}
  - fill: {field: lead.source, value: website}
~~~

| Operation | Fields |
| --- | --- |
| `rename` | `field` is the original string `schema.key`. `to` is the new field key within that schema. |
| `move` | `board` is the board ID. `from` and `to` are distinct stage IDs on that board. All three are strings. |
| `fill` | `field` is a string `schema.key`. `value` is a literal matching the target field. False, zero, empty strings and empty arrays are values. |

### Execution and safeguards

The target YAML must pass ordinary validation before planning. Run operations
in list order. A plan checks definitions, indexes, source revision and portal
routes in a read-only snapshot. The plan omits fill literals. Apply repeats
the checks while holding the exclusive engine lock. It requires permission
to create temporary tables. Large backfills block other Flow transactions
and can generate substantial WAL. Schedule a maintenance window and take a
backup. PostgreSQL checks actual uniqueness and foreign keys during apply.
Any failure rolls back all steps, history, events and the target revision.

- Rename requires the same field definition at a previously unused destination.
  Remove the old name from the target and update every reference, including
  index columns and permissions. PostgreSQL preserves existing index and
  reference bindings. No expression text is rewritten.
- Fill updates only SQL NULL. A new field is added as nullable, populated,
  then made required if configured. An existing optional field can become
  required while retaining its other settings. A fill alone can also run
  against an unchanged definition. Defaults still govern future records.
  Value validation follows field rules, including enum membership, array
  items and numeric bounds. Existing false, zero and empty values survive.
- Move requires removing the source stage. It places active cards after the
  destination queue in original order, preserving positions when the queue
  is empty. Completed placements retain completion timestamps. Placement IDs,
  local data and associations stay intact. Movement during migration does
  not run guards, notifications or stage effects. Plan business field updates
  separately. Each removed stage needs its own mapping. Check the target
  board carefully as its new routes and actions take effect on the next
  command. Other boards must remain unchanged apart from mapped portal entry
  IDs. Removing a board or changing its record schema fails.
- Mapped stages must preserve outcomes and portal contracts. Active visits
  and departed visits with pending children follow the mapped stage. The
  original visit revision remains available. Pending children must still
  have a path to an outcome. Closed, departed visits retain their history.
  A new revision prevents reuse of results from older definitions.
- Archived and deleted records participate without changing lifecycle state.
  Each affected record gets one version increment and one history entry per
  transition, even if several steps touched it. Renames count non-null values.
  A concurrent edit with a stale version must reload. Old event payloads and
  historical names are immutable. Update external filters and regenerate
  Nuxt declarations after a rename. There is no automatic reverse migration.
