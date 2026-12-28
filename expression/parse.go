// Package expression compiles typed Flow predicates for Go and PostgreSQL.
package expression

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Fields maps record keys to scalar types or arrays such as []string.
type Fields map[string]string

// Predicate holds an immutable checked expression.
type Predicate struct{ root *node }

type node struct {
	op, kind string
	value    any
	args     []*node
}

type token struct {
	text   string
	offset int
}

type parser struct {
	tokens []token
	fields Fields
	actor  string
}

var lexeme = regexp.MustCompile(`^(?:"(?:[^"\\]|\\.)*"|[a-zA-Z_][a-zA-Z0-9_]*|-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?|==|!=|>=|<=|&&|\|\||[!><(),.\[\]])`)

// Compile resolves every field before returning, including short-circuited branches.
func Compile(source string, fields Fields) (Predicate, error) {
	return CompileFor(source, fields, "")
}

// CompileFor binds actor.id as a string literal in authorization rules.
func CompileFor(source string, fields Fields, actor string) (Predicate, error) {
	if len(source) > 16384 || !utf8.ValidString(source) {
		return Predicate{}, fmt.Errorf("expected UTF-8 expression up to 16384 bytes")
	}
	p := parser{fields: fields, actor: actor}
	for rest := source; ; {
		rest = strings.TrimLeft(rest, " \n\r\t")
		offset := len(source) - len(rest) + 1
		if rest == "" {
			p.tokens = append(p.tokens, token{"", offset})
			break
		}
		text := lexeme.FindString(rest)
		if text == "" || len(p.tokens) >= 512 {
			return Predicate{}, fmt.Errorf("byte %d: invalid token or too many tokens", offset)
		}
		p.tokens = append(p.tokens, token{text, offset})
		rest = rest[len(text):]
	}
	n, err := p.parse(1)
	if err != nil {
		return Predicate{}, err
	}
	if p.peek() != "" || n.kind != "boolean" {
		return Predicate{}, p.fail("expected a complete boolean predicate")
	}
	return Predicate{n}, nil
}

func (p *parser) peek() string { return p.tokens[0].text }
func (p *parser) take() string {
	t := p.peek()
	if t != "" {
		p.tokens = p.tokens[1:]
	}
	return t
}
func (p *parser) accept(s string) bool {
	if p.peek() != s {
		return false
	}
	p.take()
	return true
}
func (p *parser) fail(reason string) error {
	return fmt.Errorf("byte %d: %s", p.tokens[0].offset, reason)
}

func precedence(op string) int {
	switch op {
	case "||":
		return 1
	case "&&":
		return 2
	case "==", "!=", ">", ">=", "<", "<=", "not", "in":
		return 3
	}
	return 0
}
func (p *parser) parse(min int) (*node, error) {
	left, err := p.atom()
	if err != nil {
		return nil, err
	}
	for precedence(p.peek()) >= min {
		op := p.take()
		level := precedence(op)
		if op == "not" {
			if !p.accept("in") {
				return nil, p.fail("expected in")
			}
			op = "not in"
		}
		right, err := p.parse(level + 1)
		if err != nil {
			return nil, err
		}
		left, err = p.make(op, left, right)
		if err != nil {
			return nil, err
		}
		if level == 3 && precedence(p.peek()) == 3 {
			return nil, p.fail("chained comparisons require parentheses")
		}
	}
	return left, nil
}

func (p *parser) atom() (*node, error) {
	t := p.take()
	switch t {
	case "":
		return nil, p.fail("missing operand")
	case "(":
		n, err := p.parse(1)
		if err != nil {
			return nil, err
		}
		if !p.accept(")") {
			return nil, p.fail("expected )")
		}
		return n, nil
	case "!":
		n, err := p.atom()
		if err != nil {
			return nil, err
		}
		return p.make(t, n)
	case "actor":
		if p.actor == "" || !p.accept(".") || !p.accept("id") {
			return nil, p.fail("expected actor.id in access rule")
		}
		return &node{op: "literal", kind: "string", value: p.actor}, nil
	case "record":
		if !p.accept(".") {
			return nil, p.fail("expected record.field")
		}
		key := p.peek()
		kind, ok := p.fields[key]
		if !ok {
			return nil, p.fail("unknown record field " + key)
		}
		p.take()
		return &node{op: "field", kind: kind, value: key}, nil
	case "true", "false":
		return &node{op: "literal", kind: "boolean", value: t == "true"}, nil
	case "[":
		args, err := p.arguments("]")
		if err != nil {
			return nil, err
		}
		kind := "[]"
		for _, arg := range args {
			if arg.op != "literal" || kind != "[]" && kind != "[]"+arg.kind {
				return nil, p.fail("expected homogeneous literal list")
			}
			kind = "[]" + arg.kind
		}
		return &node{op: "list", kind: kind, args: args}, nil
	case "exists", "empty", "contains", "startsWith", "length":
		if !p.accept("(") {
			return nil, p.fail("expected (")
		}
		args, err := p.arguments(")")
		if err != nil {
			return nil, err
		}
		return p.make(t, args...)
	}
	if t[0] == '"' {
		var v string
		if json.Unmarshal([]byte(t), &v) != nil || strings.ContainsRune(v, 0) {
			return nil, p.fail("invalid string literal")
		}
		return &node{op: "literal", kind: "string", value: v}, nil
	}
	if t[0] == '-' || t[0] >= '0' && t[0] <= '9' {
		return &node{op: "literal", kind: "number", value: json.Number(t)}, nil
	}
	return nil, p.fail("unexpected token " + t)
}

func (p *parser) arguments(end string) ([]*node, error) {
	var args []*node
	if p.accept(end) {
		return args, nil
	}
	for {
		n, err := p.parse(1)
		if err != nil {
			return nil, err
		}
		args = append(args, n)
		if p.accept(end) {
			return args, nil
		}
		if !p.accept(",") {
			return nil, p.fail("expected comma or " + end)
		}
	}
}

// Keys returns distinct record fields read by this predicate in source order.
func (p Predicate) Keys() []string {
	var keys []string
	seen := map[string]bool{}
	var walk func(*node)
	walk = func(n *node) {
		if n == nil {
			return
		}
		if n.op == "field" {
			key := n.value.(string)
			if !seen[key] {
				keys = append(keys, key)
				seen[key] = true
			}
		}
		for _, child := range n.args {
			walk(child)
		}
	}
	walk(p.root)
	return keys
}
