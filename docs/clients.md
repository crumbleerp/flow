# TypeScript client

Install the [TypeScript SDK](https://www.npmjs.com/package/@crumbleerp/flow) in your application. For Nuxt, skip to [Nuxt 4](#nuxt-4).

~~~sh
npm install @crumbleerp/flow
~~~

The ESM client uses native Fetch and GraphQL introspection. Pass your GraphQL
endpoint and the current user's token to `createClient`.

~~~ts
import { createClient } from '@crumbleerp/flow'

const flow = createClient({ endpoint, token })
const sales = flow.records('sales')
const page = await sales.where('amount', '>=', 5000)
  .where('verified', '==', true).orderBy('amount', 'desc').limit(20).get()

const created = await sales.create({ fields: { name: 'New request' } })
const moved = await flow.record(created.id, created.version)
  .pipeline('sales').move('processing')
await flow.record(moved.id, moved.version).pipeline('sales').edit({ amount: 0 })
~~~

## Session and validation

Pass the full GraphQL endpoint and a user session token (both required
strings). The optional fetch override has the native fetch signature.
Use one client per credential. Discovery is lazy, concurrent requests share
the same promise and a failed discovery can retry. inspect() returns the
GraphQLSchema. Use inspect(true) after a configuration or grant change.
The server authorizes every request. Never share a privileged client with
other users. There is no global credential or schema cache.

The builder checks available operations, field names, scalar values,
filter inputs, order and stage enums before sending the operation. Database
constraints, row predicates and transitions are checked by Flow. Unknown
operations fail with UNAVAILABLE, invalid input with INVALID_INPUT.
FlowError includes code, optional HTTP status and errors from GraphQL.
A 200 response with errors rejects. Writes are never automatically retried.
request<T>(query, variables?) sends a raw document without local validation
or enum conversion and returns the data object. Use it for custom projections.

## Records

Use the board key as the argument to records. A card on two boards has
two projections. The client selects readable fields and portal review
when present. Nullable results retain null. Relations are loaded separately.
Enum values use their original YAML strings, including escaped symbols.

| Call | Contract |
| --- | --- |
| records(board).get() | One page, default 100. Filters return independent builders. Board lists currently have no server cursor. |
| where(field, op, value) | AND across distinct predicates. Operators ==, !=, >, >=, <, <=, in (array), exists (boolean), contains, startsWith. Availability depends on field type. Repeated identical operators on a field fail. |
| stage(id), orderBy(field, direction), limit(n) | One stage, append a sort key (asc by default or desc), page size 1–1000. |
| linked(record, kind) | Direct neighbors before filtering and limiting. |
| create({ fields, stage, parent }) | All optional subject to schema. Omit stage for initial placement. Parent creates a subtask. Filters never affect creation. |
| record(id).pipeline(board).get() | Read an active placement. Supply record(id, version) for versioned writes. |
| edit(fields), attach(stage), move(stage?, {position}?) | Methods on pipeline. Omitted fields stay unchanged. Null explicitly clears an optional field. Move without stage reorders. |
| before(placement), after(placement) | Reorder against a placement UUID. Move position accepts one of before, after or edge (first or last). |
| archive(), restore(), delete() | Methods on a versioned record. Admin only. Return State. Use the returned version for the next write. Stale writes fail with CONFLICT. |
| record(id).relations({kind, after, limit}?), link(kind, target) | Read or create canonical links. Use flow.unlink(link.id) to remove one. |

## Events

~~~ts
const sub = await flow.on('stage.*', { board: 'sales', after: '0' }, async event => {
  await processEvent(event)
})
// When shutting down
sub.close()
await sub.done
~~~

on(name, handler) follows live events. Optional filters before handler are
board, stage, record, placement, visit, field and after (exclusive decimal
cursor string). Names accept domain events, exact names, prefix.* or *.
Await registration before issuing writes. Handlers run sequentially. Observe
done for disconnect, handler and authorization errors. Save cursor after
processing, deduplicate by event ID and reconnect with after. events(name,
filter) reads a replay page, default name *, optional limit, starting at zero
when after is omitted. See [delivery](events.md).

## Discussions and files

flow.comments.get(target) pages a scope or direct replies by parent. Add
after and limit for pagination. create(target, parts) accepts ordered text,
mention, image, file, video and audio parts. Use edit(id, version, parts),
delete(id, version), pin(id, value), resolve(id, value), react(id, symbol,
value). Boolean switches default to true. See [discussion](discussion.md).

~~~ts
const card = flow.record(id)
const file = await card.attachments.create(contract)
const page = await card.attachments.get()
const ticket = await card.attachments.download(file.id)
await card.attachments.delete(file.id)
~~~

Pass a Web File. For comments use flow.attachments.create(scope, file)
then post a part with attachment set to the returned ID. The lower-level
upload(scope, {name, type, size}) and confirm(id) support custom transfers.
get(id) reads metadata on flow.attachments. Direct PUT uses native fetch
without the GraphQL token. See [storage](attachments.md) and [GraphQL](graphql.md).

## Nuxt 4

Install the [Nuxt module](https://www.npmjs.com/package/@crumbleerp/flow-nuxt). It pulls in the matching client version.

~~~sh
npm install @crumbleerp/flow-nuxt
~~~

Register the module in `nuxt.config.ts`. The example enables type generation,
so set `FLOW_TYPE_TOKEN` before running Nuxt.

~~~ts
export default defineNuxtConfig({
  modules: ['@crumbleerp/flow-nuxt'],
  flow: { endpoint: 'https://flow.example.org/graphql', types: true },
})
~~~

- `flow.endpoint` is an optional string. Set it or the private
  `runtimeConfig.flow.endpoint` (takes precedence). Override either with
  `NUXT_FLOW_ENDPOINT`. An empty endpoint without an override fails with
  HTTP 500 when the server creates a client.
- `flow.types` is an optional boolean. By default discovery runs when
  `FLOW_TYPE_TOKEN` is present. Setting true requires both the endpoint
  and a discovery token at prepare or build time. Invalid credentials or
  an unreachable server fail discovery. Set false to skip it and keep
  runtime validation with string names.
- Supply `FLOW_TYPE_TOKEN` only in the build environment. Choose a role
  that can see the intended schema. Run `pnpm exec nuxt prepare` after
  schema or permission changes to refresh `.nuxt/types/flow.d.ts`. It
  describes board and stage names, readable and writable fields, enum
  values and sorting. A narrower user session may reject an operation
  that passed type checking.

In server/api/sales.get.ts the server auto-import accepts the current H3 event.

~~~ts
export default defineEventHandler(event =>
  useFlow(event).records('sales').where('amount', '>=', 100).get()
)
~~~

`useFlow(event)` reads the incoming Bearer token. For external login pass
`useFlow(event, token)` with the user's Flow session string instead.
An absent or empty session returns HTTP 401. The build credential is never
a fallback. The module reuses a client only within the same request and
session. Call the server route from browser code.

## Checking both packages

From sdk with Node 24 and pnpm 11.8.0 run the following commands.

~~~sh
pnpm install --frozen-lockfile
pnpm build
pnpm lint
pnpm typecheck
pnpm test
~~~

Live tests write records and comments. Use a disposable Flow instance with
examples/sales/files.yaml. Set FLOW_TEST_ENDPOINT to its GraphQL URL,
FLOW_TEST_TOKEN to an admin session and FLOW_TEST_READER to a reader
session. Without these three values the live cases are skipped.

## Server-side login

After authenticating the user, use an issuer on the server only.
The [login mutation](graphql.md#delegated-login) defines all input fields,
defaults, errors and the returned Session. Never expose the issuer to Nuxt
public runtime config. A user client cannot call login (UNAVAILABLE).

~~~ts
const issuer = createClient({ endpoint, token: issuerSecret })
const session = await issuer.login({
  external: user.id,
  profile: { name: user.name },
  scope: ['reader'],
  ttl: 900,
})
const client = createClient({ endpoint, token: session.secret })
~~~
