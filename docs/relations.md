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
