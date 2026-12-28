# Stage actions

See the [task example](../examples/workflow/actions.yaml). A stage may define
when.enter and when.exit. Both are optional mappings. Missing blocks are inert.
Creation and attachment run entry only. Moves check the destination guard
against the original record, run exit then entry and commit one combined
patch. Reordering never runs either block.

| Key | Value | Effect |
| --- | --- | --- |
| set | Field to value map | Assign a typed value, including managed fields. |
| unset | List of optional field names | Clear values without reapplying defaults. |
| increment | Number field to numeric delta | Add to a present number using PostgreSQL numeric. |
| append | Array field to one item | Add an item to a present array. |
| remove | Array field to one item | Remove all matching items from a present array. |
| emit | List of distinct dotted names | Queue application events in declaration order in the transaction. |

Each key is optional. Use bare keys or record.key. Each target may appear
only once per block. The entry block sees the exit result. For example,
remove waiting on exit and append reviewed on entry. Set accepts $now for
a datetime (transaction time), $actor for a string (current database role)
and $from.stage for a string where a source is guaranteed. Unknown fields,
incompatible types and conflicting targets fail validation. Initialize arrays
and counters explicitly. A missing counter or an invalid final value rolls
back the command, its history and events. No external handler runs here.
