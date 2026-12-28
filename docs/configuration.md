# YAML reference

**Implemented compiler.** Use `config.Load(path)` from Go. The
[sales example](../examples/sales/flow.yaml) includes a
[lead schema](../examples/sales/schemas/lead.yaml). Compilation works offline.
It checks definitions only. See [records](records.md) for creation and entry assignments. Permissions and other
stage effects belong to later milestones. Other design pages show proposed
syntax that this compiler rejects.

~~~yaml
schemas:
  lead:
    fields:
      name: {type: string, required: true}
      status: {type: enum, values: [pending, won], default: pending}
    indexes:
      - fields: [status, name]
~~~

## Files and names

| Path | Type and default | Rules |
| --- | --- | --- |
| `version` | Integer, 1 | Root only. Other versions fail. |
| `include` | List of strings, empty | Local paths or Go filepath.Glob patterns relative to the declaring file. Nested includes allowed. Unmatched globs, repeats and cycles fail. Use trusted files. |
| `schemas` | Map | At least one schema across all files. No merging same-name definitions. |
| `boards` | Map, empty | Each board has its own ordered stage list. |

Use one YAML document per file. Unknown keys, aliases, nulls and duplicates
fail. Use lowercase ASCII letters, digits and underscores starting with a
letter, up to 63 characters for schema, board, stage and field names. Fields
reserve id, schema, ctid, xmin, xmax, tableoid, cmin and cmax. Names are
configuration references. Human ticket numbers are undecided.

## Schema

Paths below start at `schemas.<name>`. See the lead example for a compound
index and a unique email. At least one field is required.

| Path | Type and default | Rules |
| --- | --- | --- |
| `fields.<key>.type` | Required string | string, email, boolean, number, date, datetime, enum, array, object or reference |
| `…required` | Boolean, false | Require a non-null persisted value. |
| `…managed` | Boolean, false | Marks fields for engine writes only on creation. |
| `…default` | Optional typed literal | Creation default. False, zero and empty string are explicit. No default for references. |
| `…min` | Optional finite number | Inclusive lower bound for numbers only. |
| `…values` | Required for enum only | Nonempty list of distinct nonblank strings. |
| `…items` | Required for array only | string, boolean, number, date or datetime. Empty arrays allowed. |
| `…target` | Required for reference only | Existing schema name. |
| `indexes` | List, empty | Index order is preserved. |
| `indexes[].fields` | Required list | 1–32 distinct field names. Duplicate ordered lists fail. |
| `indexes[].unique` | Boolean, false | PostgreSQL uniqueness, with distinct nulls. |

Quote dates (YYYY-MM-DD) and timestamps (RFC3339). Email literals must
parse as a bare mailbox. Objects contain JSON-compatible values with string
keys. Use `true` and `false` for booleans. For example, a number with
`min: 1` and `default: 0` fails at the default path before database access.

## Boards

Paths start at `boards.<name>`. The sales example only allows creation in
queue. Compilation checks stage references and resolves shortcuts in list
order. The future engine must check both ends of each move.

| Path | Type and default | Rules |
| --- | --- | --- |
| `schema` | Required string | An existing schema. |
| `stages` | Required nonempty list | Ordered stages. |
| `stages[].id` | Required string | Unique on the board. |
| `…name` | Optional nonempty string | Display label. Consumers can fall back to id. |
| `…initial` | Boolean, false | At most one. Requires entry.create. |
| `…entry.create`, `…entry.attach`, `…entry.portal` | Boolean, false each | Separate entry permissions for creation, attachment and portals. |
| `…from` | List or free, unrestricted if absent | Empty list blocks ordinary incoming moves. |
| `…to` | List, free, next or previous, no exits if absent | Neighbors must exist. Free expands to all other stages. Reject self, unknown or repeated names. |
| `…guard` | Optional boolean expression string, absent allows | Check record fields before entry effects. See [guards](expressions.md#stage-guards). |
| `…when.enter`, `…when.exit` | Optional action blocks | See [actions](actions.md) for assignments and events. |
| `…portals`, `…outcome` | Optional mapping and optional string | See [portals](portals.md) for target, repeat and completion rules. |

Removing or renaming used definitions requires migration. See
[storage decisions](foundation.md) for the safety policy.

## Access definitions

See [access](access.md) and the [sales example](../examples/sales/access.yaml).
The compiler validates roles and optional services across includes. Use
`roles.<id>.boards.<board>` with a list, quoted "*" or an object with allow
and optional where. Actions are view, edit, create, move, attach, link and events.
A wildcard stands alone. Field lists accept ["*"] or distinct field names.
Managed fields cannot be named for editing. The wildcard never overrides
engine validation. Predicates can compare string fields with actor.id,
the internal identity UUID bound as a string. Ordinary query filters and
workflow guards have no actor binding. Service ttl uses Go duration syntax
with a minimum of one second. Neither inheritance nor service roles can
include admin. Missing references, cycles and duplicate entries fail validation.

See [relations](relations.md) for built-in and custom links and the link action.
