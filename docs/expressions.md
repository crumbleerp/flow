# Expressions

**Implemented in Go.** Compile against the applied record schema and evaluate
on its decoded Fields. Expressions have no side effects. They cannot call
user code. The compiler checks every branch, including unreachable conditions.

~~~go
predicate, err := expression.Compile(
    "record.amount >= 5000 && record.verified",
    definition.Schemas["lead"].Types(),
)
if err != nil {
    return err
}
matches, err := predicate.Match(record.Fields)
~~~

Use ASCII record keys, JSON double-quoted strings, true, false and signed
decimal literals without exponents. Lists contain literals of a single type.
The result must be boolean. Precedence from highest to lowest is parentheses
and calls, !, comparisons and membership, &&, then ||. No chained comparisons.
Invalid input reports a one-based UTF-8 byte offset. Maximum 16 KiB and 512 tokens.

| Form | Semantics |
| --- | --- |
| == and != | Equal types only. Numbers compare by value. Email and enum use strings. |
| <, <=, >, >= | Numbers or case-sensitive strings in UTF-8 byte order. |
| in, not in | Test a scalar against a list or matching array field. Empty lists are valid. |
| exists(record.key) | Present, including false, zero and empty values. |
| empty(value) | Present string or array of length zero. |
| length(value) | Unicode code points or array elements. |
| contains(value, item) | Substring or array membership. |
| startsWith(value, prefix) | Literal string prefix. |

A missing comparison operand makes the comparison false, including != and
not in. Missing boolean fields are false in logical contexts. Negation inverts
that result. A missing length stays absent. Use exists for presence checks.
Date, timestamp, object and reference fields support presence checks only.
Array length and emptiness work for every item type. A typo such as
`true || record.amunt > 0` fails before evaluation.

## PostgreSQL

Predicate.SQL(alias, offset) returns a boolean SQL fragment, positional
arguments and an error. Supply the typed data table alias and the number
of already-bound parameters. For alias d and offset 4, the first literal
uses $5. Append arguments in returned order. Never interpolate user input.
Field identifiers come from the checked tree. String comparisons use C
collation to match Go. Integration tests compare missing, empty and populated
rows in both evaluators, including integers above the exact float64 range.

## Stage guards

Set `boards.<board>.stages[].guard` to a nonempty predicate string. An
omitted guard adds no restriction. The [approval example](../examples/sales/guarded.yaml)
requires an amount of at least 100 to create or attach a lead at pending.

~~~yaml
- id: approved
  guard: 'record.verified && exists(record.email)'
  when:
    enter:
      set: {status: won}
~~~

Invalid names and operand types fail YAML validation. On creation the
candidate includes defaults and direct input. For attachment and movement,
the engine reads shared fields under the record lock. Entry assignments
cannot satisfy their own guard. A false predicate returns flow.ErrGuard
and rolls back the entire operation, including history and events. Reordering
within the same stage skips guards. Existing boards still require explicit
migration for changes. Add the example board alongside sales to try it.
