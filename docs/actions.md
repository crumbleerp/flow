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

## Automatic moves

An optional move is a single destination stage key. Use when.enter.move
on a regular stage or portals.when.completed.move on a portal stage.
Omission leaves movement to the caller. Exit cannot initiate a move.
For a draft with a permitted route to review, this fragment starts review
immediately after creating the record.

~~~yaml
id: draft
initial: true
entry: {create: true}
to: [review]
when:
  enter:
    move: review
~~~

The compiler rejects cycles, routes blocked at either end, and conflicting
entry moves on portal stages. The engine drains queued moves after opening
the full group, in insertion order. The command budget is 128 total portal
branches and automatic moves. Each destination guard sees prior effects.
A failed guard aborts the entire command, including the triggering child
completion. Automatic moves share the same record version, history entry
and outbox operation. Use a decision stage to evaluate business outcomes.

Built-in event names are reserved. For example, emitting record.deleted
from an entry effect fails validation. Use a domain name such as task.started.
Revalidate and apply a corrected definition if upgrading an existing workflow.
