# Portals

**Implemented.** Apply [contracts.yaml](../examples/workflow/contracts.yaml)
with engine migration 3. All boards share the same contract ID and version.
Keep the latest version returned by each command.

~~~sh
flow migrate apply -c examples/workflow/contracts.yaml
flow records create contracts --set title=Hosting --set amount=100
flow records move "$id" --board contracts --to review --version 1
flow records move "$id" --board security --to cleared --version 2
flow records move "$id" --board legal --to refused --version 3
flow records move "$id" --board finance --to verified --version 4
flow records move "$id" --board contracts --to decision --version 5
~~~

The second command returns the id to use above. Review starts finance and legal.
Legal starts security. Moving legal before security finishes returns ErrWaiting.
After legal refuses and finance verifies, reviews becomes 1 and the parent
can move to decision. Refusal counts as completion. The parent stays in
review until a caller explicitly moves it.

## Stage configuration

| Path relative to a stage | Type and default | Rules |
| --- | --- | --- |
| entry.portal | Boolean, false | Allow this stage as a portal destination independently of creation and attachment. |
| outcome | Optional string key | Marks a terminal child result. No exits, entry permissions or nested portals on that stage. |
| portals | Optional mapping | Open a new group on every real entry. A reorder never creates a group. |
| portals.open | Required nonempty mapping | One entry per target board. Every board must use the same schema. Reject cycles and missing targets. |
| portals.open.<board>.stage | Required string | Target must permit portal entry and have a path to an outcome. Runtime guards still apply. |
| portals.open.<board>.repeat | new or reuse, default new | Start a new run or reuse a matching completed outcome. Active placements cause ErrConflict. |
| portals.open.<board>.watch | List of shared keys | Required nonempty for reuse. Each key must exist. Accept bare names or record.key. |
| portals.wait | all, any or none, default all | Gate parent movement as described below. Shared field edits remain possible. |
| portals.when.completed | Optional [actions](actions.md) | Run once when the condition is satisfied on the current visit. |

Opening runs depth first in sorted board-key order. Child guards see the
current shared fields. Each child runs its own entry actions. A command may
traverse at most 128 branches including nested and reused ones. A guard failure,
duplicate active placement or failed action rolls back every branch and the
parent move. All changes share one history entry, version and outbox operation.

## Completion and repeat visits

All waits for every child. Any unlocks on the first outcome and leaves
remaining runs active. Late outcomes cannot fire completion twice. None
never blocks movement. Its completion actions run when all finish only if
the parent is still on that visit. A new visit has a distinct ID even after
returning to the same stage. Archive freezes the record across all boards.

A child reaching an outcome keeps its persisted placement with completed
time and disappears from active lists. The outcome belongs to the branch.
Reuse checks the same record, parent board and stage, target board, applied
revision and watched values at opening. A matching completed result skips
new child entry effects. Changing amount in the example invalidates the
prior finance check. An unchanged amount can reuse it. Legal always restarts.

Events include portal.opened, portal.reused, placement.completed and
portal.completed. History stores branch details with the parent operation.
Optional portals.when.completed.move moves the parent to a permitted stage
when the wait condition is met. It runs regardless of approval or refusal.
For example, add `move: decision` beside increment in a fresh copy of the
contracts example and omit the final manual move. See [automatic moves](actions.md#automatic-moves).

## Reading progress

Get, List and mutation results include an optional review on each placement.
It is absent away from portal stages. To inspect the example from the CLI,
run `flow records get "$id"` after entering review.

| Placement path | Type | Meaning |
| --- | --- | --- |
| review.id | UUIDv7 | Stable for this visit only. |
| review.wait | all, any or none | Effective wait policy, including its default. |
| review.waiting | Boolean | True when the group blocks moving out of the stage. |
| review.completed | Boolean | True once the group's completion condition has fired. |
| review.branches | Map | Keys are target board IDs. |
| review.branches.<board>.placement | UUIDv7 | Child placement, including a previous run when reused. |
| review.branches.<board>.outcome | Optional string | Absent while the branch is running. |
| review.branches.<board>.reused | Boolean | True if a previous result satisfied this branch. |

For any, completed can be true alongside pending branches. For none,
waiting is always false. Read the legal placement to inspect its nested
security branch. Inspect results before moving the parent off the stage.

When a worker completes their last visible placement, Move returns that
completed run once with its field permissions. Subsequent active reads
return ErrMissing unless another placement is visible.
