# Relations and subtasks

A relation connects two **record UUIDs**. The same relation follows a record
across placements. A subtask is an independent record with a parent link.
A [portal](portals.md) places the same record on another board.

## Configuration

The three built-in definitions below are always available. Omit them or
repeat them unchanged. The fourth definition is an example extension.

~~~yaml
relations:
  parent: {inverse: children, cardinality: one, acyclic: true}
  blocks: {inverse: blocked_by, cardinality: many, acyclic: true}
  related: {symmetric: true, cardinality: many}
  duplicate: {inverse: duplicates, cardinality: one, acyclic: true}
~~~

| YAML path | Type, default and validation |
| --- | --- |
| relations | Optional map of canonical names to rules, merged across includes. Names use the same lowercase identifier syntax as boards. |
| relations.K.inverse | Optional distinct reverse traversal name. Omission gives forward traversal only for directed links. A name cannot overlap a canonical or inverse name. |
| relations.K.cardinality | String, many by default. one permits a single outgoing link per source, or one incident edge per endpoint for symmetric relations. |
| relations.K.symmetric | Boolean, false. True exposes both directions under K and disallows an explicit inverse. |
| relations.K.acyclic | Boolean, false. True forbids paths back to the source, including through archived records. Self-links are always invalid. |

Kinds are independent. A blocks link describes a dependency. It has no
automatic effect on transitions. Adding a kind is additive. Removing or
changing a kind requires an explicit migration. See the [sales example](../examples/sales/relations.yaml).

## Embedded API

~~~go
child, err := app.Records("sales").Create(ctx, flow.Create{
    Parent: parent.ID,
    Fields: flow.Fields{"name": "Verify contact"},
})
if err != nil { return err }
edge, err := app.Link(ctx, child.ID, "blocks", followUp.ID)
if err != nil { return err }
page, err := app.Relations(ctx, parent.ID, flow.Links{Kind: "children"})
if err != nil { return err }
_, err = app.Unlink(ctx, edge.ID)
~~~

Create.Parent is an optional record UUID. Omission creates an independent
record. When supplied, creation, stage effects, placement, the parent link,
history and events commit together. Failure leaves no orphan. Link existing
records with Link(child, "parent", parent) or Link(parent, "children", child)
after the context argument. A second parent fails with ErrCardinality. Unlink
the old relation by UUID before assigning another parent. Removing the link
never deletes the child.

Relation.ID is a UUIDv7. Kind, Source and Target always use the canonical
direction. For symmetric links the smaller UUID is Source. The reverse link
is the same edge. Duplicate pairs cannot coexist. An unknown kind or a self
link returns ErrRelation. ErrCycle rejects a path back to the source. One
transaction lock per constrained kind serializes competing graph changes.
A new link after removal receives a new UUID. Stale unlink requests return
ErrMissing. Link changes have their own history and leave both record
versions unchanged.

Relations takes a record UUID and flow.Links. Kind is an optional direction
name. Omit it to inspect all incident links. After is an optional exclusive
relation UUID in ascending UUID order. Limit defaults to 100, range 1–1000.
Only active visible endpoints count toward the page. Traversal is one hop.

## Access and lifecycle

Reading requires view on both records. Creating or removing a link requires
view and link together on a visible placement of each record. A new subtask
also needs create and field permissions on its destination. Hidden endpoints
return ErrMissing. Visible endpoints without link permission return ErrDenied.
Archive hides and freezes incident links while retaining cardinality and cycle
constraints. Restore makes them visible again subject to permissions. Terminal
deletion retires all incident links atomically. Other records survive, including
children of a deleted parent. No outbound action runs automatically.

## Querying linked records

~~~go
children, err := app.Records("sales").Query().
    Linked(parent.ID, "children").
    Where("record.amount >= 10").
    OrderBy("-amount").Limit(20).Get(ctx)
~~~

The equivalent List.Linked accepts a pointer to flow.Linked with a required
Record UUID and Kind traversal name. Omit Linked for an unrestricted board
query. The anchor may live on another board. The engine first verifies its
visibility and selects direct neighbors in SQL before ordering and limiting.
Results are projected for the requested board only. No transitive traversal
or automatic inclusion of grandchildren occurs.
