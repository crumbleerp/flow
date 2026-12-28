package expression

import (
	"cmp"
	"fmt"
	"math/big"
	"strings"
	"unicode/utf8"
)

// Match evaluates a predicate on a decoded record. Absent comparisons are false.
func (p Predicate) Match(fields map[string]any) (bool, error) {
	if p.root == nil {
		return false, fmt.Errorf("uncompiled predicate")
	}
	value, err := p.root.eval(fields)
	return value == true, err
}

func (n *node) eval(fields map[string]any) (any, error) {
	switch n.op {
	case "literal":
		return n.value, nil
	case "field":
		return fields[n.value.(string)], nil
	}
	values := make([]any, 0, len(n.args))
	for _, arg := range n.args {
		v, err := arg.eval(fields)
		if err != nil {
			return nil, err
		}
		if n.op == "&&" && v != true {
			return false, nil
		}
		if n.op == "||" && v == true {
			return true, nil
		}
		values = append(values, v)
	}
	if n.op == "list" {
		return values, nil
	}
	a := values[0]
	switch n.op {
	case "&&":
		return true, nil
	case "||":
		return false, nil
	case "!":
		return a != true, nil
	case "exists":
		return a != nil, nil
	case "empty", "length":
		if a == nil {
			if n.op == "empty" {
				return false, nil
			}
			return nil, nil
		}
		var size int
		switch v := a.(type) {
		case string:
			size = utf8.RuneCountInString(v)
		case []any:
			size = len(v)
		default:
			return nil, fmt.Errorf("invalid collection for %s", n.op)
		}
		if n.op == "empty" {
			return size == 0, nil
		}
		return size, nil
	}
	b := values[1]
	if a == nil || b == nil {
		return false, nil
	}
	switch n.op {
	case "startsWith", "contains":
		if text, ok := a.(string); ok {
			sub, ok := b.(string)
			if !ok {
				return nil, fmt.Errorf("expected string")
			}
			if n.op == "startsWith" {
				return strings.HasPrefix(text, sub), nil
			}
			return strings.Contains(text, sub), nil
		}
		return member(b, a, n.args[1].kind)
	case "in", "not in":
		found, err := member(a, b, n.args[0].kind)
		return found != (n.op == "not in"), err
	}
	order, err := compare(a, b, n.args[0].kind)
	if err != nil {
		return nil, err
	}
	switch n.op {
	case "==":
		return order == 0, nil
	case "!=":
		return order != 0, nil
	case ">":
		return order > 0, nil
	case ">=":
		return order >= 0, nil
	case "<":
		return order < 0, nil
	default:
		return order <= 0, nil
	}
}

func member(item, collection any, kind string) (bool, error) {
	items, ok := collection.([]any)
	if !ok {
		return false, fmt.Errorf("expected list")
	}
	for _, v := range items {
		diff, err := compare(item, v, kind)
		if err != nil {
			return false, err
		}
		if diff == 0 {
			return true, nil
		}
	}
	return false, nil
}

func compare(a, b any, kind string) (int, error) {
	switch kind {
	case "number":
		x, ok := new(big.Rat).SetString(fmt.Sprint(a))
		y, valid := new(big.Rat).SetString(fmt.Sprint(b))
		if ok && valid {
			return x.Cmp(y), nil
		}
	case "boolean":
		x, ok := a.(bool)
		y, valid := b.(bool)
		if ok && valid {
			if x == y {
				return 0, nil
			}
			return 1, nil
		}
	case "string":
		x, ok := a.(string)
		y, valid := b.(string)
		if ok && valid {
			return cmp.Compare(x, y), nil
		}
	}
	return 0, fmt.Errorf("invalid %s comparison", kind)
}
