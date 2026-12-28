# Foundation decisions

**Accepted design.** See the [roadmap](#delivery) for implementation order.
Flow is a headless, single-tenant Go engine licensed under Apache-2.0.
One installation owns one PostgreSQL database. No tenant column, frontend,
AI service or external automation runtime is required.

## Storage

Use a shared identity and typed extension tables (option C). A record has one
UUIDv7, a schema discriminator, a write version and lifecycle timestamps in
`flow.records`. Each schema owns one physical table under `data`. Its primary
key refers to the same record. Match the discriminator as well as the ID so
a lead cannot acquire a contract row. Create both rows in one transaction.
Use native columns for business fields and ordered indexes from YAML.

Placements refer to the shared record. Keep pipeline, stage, position,
completion and local fields on the placement. Enforce one active placement
per record and board. Repeated visits retain prior completed runs. Comments,
relations, event history and attachments can reference the stable record ID
independently of any placement. See [workflows](workflow.md) and [access](access.md).

## Identity boundaries

Use UUIDv7 for persisted internal entity IDs. YAML keys currently address
definitions within a configuration. A field belongs to its schema and a stage
to its board. A display label can change independently. No automatic rename
inference. Do not bind human-facing ticket numbers to storage keys.

**Open for discussion.** A record-wide number travels through portals unchanged.
A placement number identifies a particular board run, so one record can have
several numbers. External references may instead be separately scoped lookup
keys. Decide scope, allocation, reuse on repeat, prefix changes and import
collisions before adding any of these. Whether configuration names should
resolve through permanent IDs across renames is also open.

## Configuration and migrations

The root YAML format version defaults to 1. Support one file or relative
include patterns. Report conflicting names with source locations. Use boards
for pipeline definitions in YAML. Stage order is significant. Keep the format
version independent from both migration histories.

Track engine DDL separately from applied user configuration. Plan without
writing. Recompute under a transaction lock before applying. Commit schema,
indexes and the applied revision together. Reject unsafe changes until an
explicit migration preserves all values, references and ongoing placements.
Never infer a drop from a missing file. Protect archived and deleted records
too. GraphQL introspection must reflect the committed revision.

## Delivery

1. Foundation and schema compiler, validation CLI, PostgreSQL migration planner.
2. Records, placements, ordered stages, movement and embedded Go API.
3. Expressions and shared queries, workflow actions and nested portals.
4. Transactional events, history, identities, keys and permissions.
5. Generated GraphQL schema, subscriptions, relations, discussions and S3.
6. TypeScript runtime, Nuxt type generation, container and release distribution.

Each slice includes its tests and English reference pages. Keep business rules
in one Go engine across CLI, embedded calls and GraphQL. Ship externally
accessible data operations only with authorization. Consumers automate their
own integrations using domain events.
