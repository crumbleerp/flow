# GraphQL

Mount the embedded HTTP handler on a trusted host connected to a migrated
Flow database. See [access](access.md) for issuing session keys. The server
reads the applied configuration from PostgreSQL on every request. Editing
a local YAML file only takes effect after a successful migration.

~~~go
mux.Handle("/graphql", flow.GraphQL(app))
~~~

POST a JSON object with query (required string), operationName (required
when choosing between operations) and variables (optional object). Send
Content-Type application/json and Authorization Bearer followed by a user
session key. Missing, expired, revoked and issuer keys return 401. There is
no database-host fallback. Invalid operations return 400. Inspect errors
alongside data for execution errors even on 200. Responses are private and
uncached. The handler limits requests to 1 MiB, documents to 64 KiB and
estimated operation cost to 20,000. Each root mutation commits separately.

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
