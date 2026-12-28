package expression

import (
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// SQL emits a PostgreSQL predicate over the specified record table alias.
// Offset is the number of parameters already used by the enclosing query.
func (p Predicate) SQL(alias string, offset int) (string, []any, error) {
	if p.root == nil || offset < 0 || offset > 65535-512 || alias == "" {
		return "", nil, fmt.Errorf("invalid predicate, alias or parameter offset")
	}
	b := builder{alias: alias, offset: offset}
	sql := b.render(p.root)
	return "COALESCE(" + sql + ",false)", b.args, nil
}

type builder struct {
	alias  string
	offset int
	args   []any
}

func (b *builder) render(n *node) string {
	switch n.op {
	case "field":
		key := pgx.Identifier{b.alias, n.value.(string)}.Sanitize()
		if n.kind == "string" || n.kind == "[]string" {
			return "(" + key + ` COLLATE "C")`
		}
		return key
	case "literal":
		value := n.value
		cast := `::text COLLATE "C"`
		switch n.kind {
		case "number":
			cast = "::text::numeric"
			value = fmt.Sprint(value)
		case "boolean":
			cast = "::boolean"
		}
		b.args = append(b.args, value)
		return fmt.Sprintf("($%d%s)", len(b.args)+b.offset, cast)
	case "list":
		parts := make([]string, len(n.args))
		for i, arg := range n.args {
			parts[i] = b.render(arg)
		}
		return "ARRAY[" + strings.Join(parts, ",") + "]"
	}
	if (n.op == "length" || n.op == "empty") && n.args[0].kind == "[]" {
		if n.op == "empty" {
			return "TRUE"
		}
		return "0"
	}
	x := b.render(n.args[0])
	switch n.op {
	case "exists":
		return "(" + x + " IS NOT NULL)"
	case "!":
		return "(NOT COALESCE(" + x + ",false))"
	case "length", "empty":
		fn := "char_length"
		if strings.HasPrefix(n.args[0].kind, "[]") {
			fn = "cardinality"
		}
		size := fn + "(" + x + ")"
		if n.op == "empty" {
			return "COALESCE(" + size + "=0,false)"
		}
		return size
	}
	// An untyped empty list needs no array cast. Keep the operand in SQL
	// even for an always-false test so every bound parameter is accounted for.
	if n.args[1].kind == "[]" {
		if n.op == "not in" {
			return "(" + x + " IS NOT NULL)"
		}
		return "(" + x + " IS NOT NULL AND false)"
	}
	y := b.render(n.args[1])
	if n.args[0].kind == "[]" {
		return "(" + y + " IS NOT NULL AND false)"
	}
	var expr string
	switch n.op {
	case "&&":
		expr = x + " AND " + y
	case "||":
		expr = x + " OR " + y
	case "in":
		expr = x + " = ANY(" + y + ")"
	case "not in":
		expr = x + " <> ALL(" + y + ")"
	case "contains":
		if n.args[0].kind == "string" {
			expr = "strpos(" + x + "," + y + ")>0"
		} else {
			expr = y + " = ANY(" + x + ")"
		}
	case "startsWith":
		expr = "starts_with(" + x + "," + y + ")"
	case "==":
		expr = x + " = " + y
	default:
		expr = x + " " + n.op + " " + y
	}
	return "COALESCE((" + expr + "),false)"
}
