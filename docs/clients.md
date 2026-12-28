# Clients and events

**Design stage.** Method names are the intended interface. Arguments, result
shapes and error codes are illustrative until backed by adapter tests.

## TypeScript runtime

`sdk/typescript` owns transport, GraphQL introspection, validation and the query
builder. The client accepts string identifiers. It never writes generated SDK
source. Runtime introspection can reject an unknown field before a request.
Flow still validates every operation against the applied schema and grants.

~~~ts
import { createClient } from '@crumbleerp/flow'

const flow = createClient({ endpoint, token })
const requests = flow.records('request')

const page = await requests
  .where('salary', '>=', 5000)
  .where('verified', '==', true)
  .orderBy('salary', 'desc')
  .limit(20)
  .get()

const created = await requests.create({
  pipeline: 'inbox',
  fields: { title: 'New request' }
})

const request = flow.record(created.id)
await request.edit({ title: 'Updated request' })
await request.pipeline('inbox').move('processing')
await request.archive()
await request.restore()
~~~

| Method | Scope | Behavior |
| --- | --- | --- |
| `get()` | Collection or ID | Read one page or a single accessible record. |
| `create(input)` | Collection | Validate schema and permitted entry stage. |
| `edit(fields)` | Record | Patch supplied fields. An omitted field stays unchanged. |
| `pipeline(id).move(stage)` | Placement | Select an existing placement and validate a transition. |
| `archive()` | Record | Hide from ordinary reads and preserve for restoration. |
| `restore()` | Archived record | Restore after checking placement compatibility. |
| `delete()` | Record | Terminal soft deletion. A later restore must fail. |

The proposed builder returns a new query for every filter. Reusing the base
collection above for create must not carry filters from the prior read.
Use cursor pagination and stable ordering. An expression for the equivalent
CLI filter follows.

~~~sh
flow records list --where 'record.salary >= 5000 && record.verified'
~~~

Structured GraphQL filters and CLI predicates use the [same query model](workflow.md).
The applied YAML schema drives introspection. Validate argument types, filter
operators and selected fields against the caller's permissions.

## Nuxt type generation

`sdk/nuxt` wraps the same runtime. The module reads the applied schema during
Nuxt preparation and publishes declarations under .nuxt for useFlow(). Resolve
fields, enum values, pipeline IDs and stages from the schema and configuration
metadata available during preparation. A stage ID should narrow to the selected
pipeline. Field names from an unrelated record schema should fail type checking.

~~~ts
export default defineNuxtConfig({
  modules: ['@crumbleerp/flow-nuxt'],
  flow: { endpoint: 'https://flow.example.org/graphql' }
})
~~~

~~~ts
const flow = useFlow()
const pending = await flow.records('request')
  .where('status', '==', 'pending')
  .get()
~~~

Keep credentials server-only and scope the runtime client to the current request.
Type metadata is a developer aid. It grants no permissions. Offline snapshots,
schema drift handling and the metadata format for pipeline-specific IDs remain
open. There is no separate flow generate command.

## Events

~~~ts
flow.on('request.accepted', event => notify(event.record))

flow.on('stage.entered', {
  pipeline: 'inbox',
  stage: 'accepted'
}, event => log(event.id))
~~~

The first listener follows a domain event emitted by `when.enter.emit`. Keep
that name stable if the stage is renamed. The second follows the physical stage.
Support exact names, domain wildcards and a global wildcard. Use the event ID
to deduplicate retries and the operation ID to group related changes. Resume
from a saved cursor after a disconnect. Recheck access at delivery time.

## Placement order and files

Proposed fluent calls use a record ID for the card and a placement ID for
the anchor. Each awaited call below is an independent example.

~~~ts
const card = flow.record(id)
const sales = card.pipeline('sales')
await sales.before(otherPlacementId)
await sales.after(otherPlacementId)
await sales.move('review', { position: { before: reviewPlacementId } })
await card.attachments.create(file)
~~~

See [manual order](workflow.md#manual-order) for persisted positions and
[attachments](attachments.md) for direct card uploads without comments.
