# GraphQL

Run [flow serve](cli.md#graphql-server) or mount the embedded HTTP handler on a trusted host connected to a migrated
Flow database. See [access](access.md) for issuing session keys. The server
reads the applied configuration from PostgreSQL on every request. Editing
a local YAML file only takes effect after a successful migration.

~~~go
mux.Handle("/graphql", flow.GraphQL(app))
~~~

POST a JSON object with query (required string), operationName (required
when choosing between operations) and variables (optional object). Send
Content-Type application/json and Authorization Bearer followed by a user
session or issuer key. Missing, expired and revoked keys return 401. There is
no database-host fallback. Invalid operations return 400. Inspect errors
alongside data for execution errors even on 200. Responses are private and
uncached. The handler limits requests to 1 MiB, documents to 64 KiB and
estimated operation cost to 20,000. Each root mutation commits separately.

## Delegated login

Use an issuer bearer key on the backend after authenticating the user. Its
schema exposes only revision, introspection and login. Session keys cannot
call login. Use a service with a default role or grant the role in advance.

~~~graphql
mutation Login($profile: JSON) {
  login(external: "user_519", profile: $profile, scope: ["reader"], ttl: 900) {
    subject secret expires
  }
}
~~~

| Argument | Contract |
| --- | --- |
| external | Required String, nonblank, at most 512 bytes. Stable within the issuer. |
| profile | Optional JSON variable, e.g. `{"name":"Alex"}`. Omitted fields persist. Null members clear values. See [profile](access.md#identity-profile). |
| scope | Optional list of role strings, defaults to all permitted grants. An empty list issues a powerless session. |
| assign | Optional role list, defaults to no changes. Adds grants only with assignment permission. |
| ttl | Optional Int in seconds from 1 to the service cap, defaulting to that cap (maximum 86400). |

Session.subject is the stable identity ID. Session.secret is the new bearer
string returned once. Session.expires is its RFC3339 UTC expiration string.
All three are non-null. Keep both keys private. An undelegated role produces
FORBIDDEN and rolls back the profile change. Invalid TTL outside 1–86400
returns INVALID_INPUT. Invalid profiles or service lifetime violations
return OPERATION_FAILED. No database migration is required.

## Introspection

~~~graphql
query Discover {
  revision
  __schema { queryType { fields { name } } mutationType { fields { name } } }
  __type(name: "Stage_sales") { enumValues { name description } }
}
~~~

Revision is the applied configuration number as an ID. Re-introspect after
changes to roles, keys or configuration. Types derive from the union of
potential grants for this session. A predicate can further hide rows or
make fields null on individual records. The engine checks permissions again
on every operation. A reader in [sales](../examples/sales/access.yaml) has
no mutation root and cannot select amount, even via aliases or fragments.

For board B the type Record_B has id (shared UUID), version (Int), stage
(Stage_B), placement (UUID), position (exact decimal string) and fields
(Fields_B, omitted if no readable keys). Stage and field enums use the YAML
symbols directly. Reserved symbols true, false, null, names starting with
double underscores or Value_, and non-GraphQL names use Value_ plus the hex
of their UTF-8 bytes. Enum descriptions preserve original strings.
Numbers map to Float, booleans to Boolean, references to ID, arrays to lists,
objects to JSON variables and remaining scalars to String. Use ISO date
strings and RFC 3339 timestamps. Field descriptions identify the YAML type.

## Queries

~~~graphql
query Leads {
  list_sales(stage: processing, where: {amount: {gte: 10}, status: {in: [processing, won]}},
             orderBy: [amount_desc], limit: 20) {
    id version stage placement position fields { name amount status }
  }
}
~~~

Use get_sales(id: ID!) for one active placement. List arguments are optional.
Limit is 1–1000, default 100. Stage defaults to all active stages. Sort with
an ordered list of field_asc or field_desc keys. Ties use stage and manual
order. Where combines conditions with AND. Every field supports exists.
Strings, enums, numbers and booleans support eq, ne and in. Ordered values
also support gt, gte, lt and lte. Strings and emails accept startsWith and
contains. The [engine](expressions.md) validates filters, applies visibility
before pagination and binds values as SQL parameters.

## Mutations

~~~graphql
mutation Create {
  create_sales(fields: {name: "Alex", amount: 10}) { id version stage }
}
~~~

~~~graphql
mutation Process($id: ID!, $version: Int!) {
  move_sales(id: $id, version: $version, stage: processing) {
    version stage fields { status }
  }
}
~~~

The board suffix is the exact YAML key. Mutations return the same board
projection as get. An invisible result rolls the operation back.

| Field | Inputs |
| --- | --- |
| create_B | Optional stage defaults to the initial stage. Optional fields of type Create_B use configured defaults on omission. |
| edit_B | Required id, version and fields of type Edit_B. Null clears an optional value. Omission preserves it. Managed fields are excluded. |
| move_B | Required id and version. Optional stage defaults to the current stage. Choose at most one placement UUID before or after, or edge first or last. |
| attach_B | Required id, version and destination stage accepting attachments. |
| archive, restore, delete | Admin only. Required id and version. Return State with id, version and status. Delete is terminal. |

Use the latest version. A stale write returns CONFLICT in errors[].extensions.code.
Invalid transitions, missing placements and denied commands return stable
codes. Errors from storage are masked. See [record rules](records.md).

## Events and subscriptions

Query.events and Subscription.events appear for sessions with event access.
Both use [the engine's event filters and visibility rules](events.md).
With the example manager key, events for amounts of 1000 or more stay hidden
even when the inherited reader grant permits viewing a record name.

~~~graphql
subscription Watch($name: String!) {
  change: events(name: $name, board: sales, after: "0") {
    id cursor name stage record payload
  }
}
~~~

POST the same JSON envelope with variables {"name":"stage.entered"} and
Accept text/event-stream. The explicit media type is case-insensitive. Missing, unrelated or zero-weight stream types return 406.
One connection carries one operation. The server sends a ready comment
after registration, next events containing GraphQL results in the data line,
and keepalive comments every 15 seconds. Disconnect to cancel. Terminal
errors are sent as a final next result with errors followed by complete when
the connection still permits writing. The session is checked again at delivery
and on idle polls. A failed delivery or revoked key closes the stream.

Save cursor after processing a result. Reconnect with after set to that decimal
string for exclusive replay. Omit after for live-only delivery. Zero replays
all matching events before following. Deduplicate by event id. GraphQL stores
no consumer checkpoint. A normal JSON query can replay one page at a time.

~~~graphql
query Replay {
  events(name: "stage.*", board: sales, after: "0", limit: 20) {
    id cursor name record version stage
  }
}
~~~

Query after defaults to zero. Query limit defaults to 100 (1–1000). Optional
name defaults to "*" and accepts exact or prefix.* matches. Optional board
uses the EventBoard enum, stage and field use string keys, record, placement
and visit use UUIDs. Filters combine with AND. Field selects field.changed.
Other event fields include operation, ordinal, actor, created, board, placement
and visit. Restricted payloads contain at most a visible changed field name.

## Local walkthrough

Apply examples/sales/access.yaml and run flow serve in one terminal. In a
second trusted shell with the same FLOW_DATABASE_URL and no FLOW_API_KEY,
issue a test session and inspect the schema. Keep tokens out of logs.

~~~sh
token=$(flow identities login example --assign manager | jq -er .secret)
curl -sS http://127.0.0.1:8080/graphql \
  -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  --data '{"query":"{ revision __schema { queryType { fields { name } } } }"}'

curl -sSN http://127.0.0.1:8080/graphql \
  -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -H 'Accept: text/event-stream' \
  --data '{"query":"subscription { events(board: sales) { cursor name stage } }"}'
~~~

Create a sales lead from another terminal. The stream shows the committed
events. Stop curl and unset token when finished. The manager predicate hides
leads with amount greater than or equal to 1000.

## Portal reviews

Boards with portal stages expose review. It is null without a current visit.
Select id, wait, waiting, completed and branches { board placement outcome
reused }. The group reports its actual wait state even when some branches
are hidden. Each branch requires view access on the target board. A move
that completes a portal returns that run's final placement and stage.
Subsequent active lists exclude the completed placement. For example, in
[contracts](../examples/workflow/contracts.yaml) a move_finance to verified
sets the outcome on the parent review and removes the task from list_finance.

## Relations and subtasks

Use [the sales relations configuration](../examples/sales/relations.yaml)
with the coordinator role. Introspect RelationKind for all forward and inverse
names. The catalog changes after migration without restarting the server.
The API checks view access on both endpoints before returning an edge.

~~~graphql
mutation AddTask($parent: ID!) {
  create_sales(parent: $parent, fields: {name: "Review"}) {
    id version relations(kind: parent) { id kind target }
  }
}
~~~

~~~graphql
query Children($parent: ID!) {
  list_sales(linked: {record: $parent, kind: children}, limit: 20) {
    id stage fields { name }
  }
  relations(record: $parent, kind: children) { id source target }
}
~~~

- The optional parent argument on create_B requires the link action, as do
  link(source: ID!, kind: RelationKind!, target: ID!) and unlink(id: ID!).
  The latter takes a relation UUID. Both mutations return the canonical
  Relation with id, kind, source and target. A cycle yields CYCLE, a second
  parent yields CARDINALITY and a self-link yields RELATION.
- Query.relations requires the record UUID. Record_B.relations uses the
  selected record. Both accept optional kind, after (exclusive link UUID)
  and limit (default 100, range 1–1000). Omitted kind includes incoming
  and outgoing links. A filter follows the named direction.
- list_B.linked accepts a Linked input with required record UUID and kind.
  Results use the target board's field permissions, ordering and limit.
- Event.relation is the link UUID on relation.created and relation.deleted.
  Record filters match either endpoint. See [events](events.md#relations).

## Discussion

A key with chat access or a visible board with discuss can discover Comment.
Every call checks the selected scope. See [permissions and limits](discussion.md).

~~~graphql
mutation {
  post(scope: {type: instance}, content: [{type: text, text: "Review"}]) {
    id version content { type text }
  }
}
query {
  comments(scope: {type: instance}, limit: 25) {
    id root parent actor created version scope { type id }
    pinned resolved deleted replies content { type text identity }
    reactions { symbol count mine }
  }
}
~~~

comments and post take exactly one of scope (ScopeInput) or parent (ID).
Use a parent message UUID to read direct replies or to reply. Pass after
(ID) for the next page. post requires content ([PartInput!]!). To mention
someone use type mention and identity instead of text. Use editComment(id,
version, content) or deleteComment(id, version) with a current integer
version. Use pin(id, value), resolve(id, value) on roots or react(id, symbol,
value) on individual messages. All arguments here are required. A false
Boolean value reverses the corresponding action. All return Comment.
A closed thread returns RESOLVED on reply. Invalid parts return INVALID_COMMENT.
Event.comment carries the message UUID on replay and subscriptions.

Invalid identifiers, out-of-range pagination limits and invalid writable
fields return INVALID_INPUT in extensions.code. Writable field errors name
the path in the message, for example `fields.name: required field`.

Pass user text and reaction symbols as JSON variables. The current parser
rejects characters outside the Basic Multilingual Plane in inline GraphQL
strings, including a literal thumbs-up emoji. Variables preserve them.

~~~graphql
mutation React($id: ID!, $symbol: String!) {
  react(id: $id, symbol: $symbol, value: true) {
    reactions { symbol count mine }
  }
}
~~~

~~~json
{"id":"01a2bcdb-1e35-7bf4-bf23-43daacd63c84","symbol":"👍"}
~~~

Replace id with the message UUID. Sending the same reaction twice under
one identity leaves the count unchanged.

## Files and media

~~~graphql
mutation {
  upload(scope: {type: instance}, name: "test.txt", type: "text/plain", size: 5) {
    id url
  }
}
~~~

Upload accepts a required FileScope, String name, String type and Int size.
Use card with a record UUID for direct files. For messages use the exact
thread scope, including record for a shared discussion. Supply scope.id for
all except instance. PUT hello to the returned URL as text/plain. Then
confirm the upload, changing the variable to its attachment UUID.

~~~graphql
mutation Confirm($id: ID!) {
  confirm(id: $id) { id name size type author }
}
mutation Publish($id: ID!) {
  post(scope: {type: instance}, content: [
    {type: text, text: "Review"}
    {type: file, attachment: $id}
  ]) { id content { type attachment } }
}
query Download($id: ID!) {
  file(id: $id) { name size type author }
  download(id: $id) { url }
}
~~~

Run each operation separately. Card files appear on confirmation under
files(record: ID!, after: ID, limit: Int). Use the last file UUID and a
limit of 1–1000 (default 100). The deleteFile(id: ID!) mutation returns
the removed UUID. Message files require a post or edit and follow the
discussion grants. Event.attachment exposes their UUID. See [storage
limits](attachments.md). ATTACHMENTS_DISABLED means no active storage,
INVALID_ATTACHMENT indicates a failed verification or invalid binding,
STORAGE_UNAVAILABLE indicates a storage or credential failure.
