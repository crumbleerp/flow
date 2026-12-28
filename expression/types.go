package expression

import "strings"

func (p *parser) make(op string, args ...*node) (*node, error) {
	count := 2
	switch op {
	case "exists", "empty", "length", "!":
		count = 1
	}
	if len(args) != count {
		return nil, p.fail("wrong argument count for " + op)
	}
	a := args[0].kind
	b := ""
	if count == 2 {
		b = args[1].kind
	}
	array := strings.HasPrefix(a, "[]")
	ok := false
	kind := "boolean"
	switch op {
	case "exists":
		ok = args[0].op == "field"
	case "!":
		ok = a == "boolean"
	case "&&", "||":
		ok = a == "boolean" && b == "boolean"
	case "==", "!=":
		ok = a == b && (a == "string" || a == "number" || a == "boolean")
	case ">", "<", ">=", "<=":
		ok = a == b && (a == "number" || a == "string")
	case "in", "not in":
		ok = (a == "string" || a == "number" || a == "boolean") && (b == "[]"+a || b == "[]")
	case "contains":
		ok = a == "string" && b == "string" || a == "[]"+b && b != "" || a == "[]" && (b == "string" || b == "number" || b == "boolean")
	case "startsWith":
		ok = a == "string" && b == "string"
	case "empty", "length":
		ok = array || a == "string"
		if op == "length" {
			kind = "number"
		}
	}
	if !ok {
		return nil, p.fail("incompatible types for " + op)
	}
	return &node{op: op, kind: kind, args: args}, nil
}
