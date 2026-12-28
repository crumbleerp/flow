package config

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/crumbleerp/flow/schema"
	"go.yaml.in/yaml/v3"
)

var documentType = reflect.TypeFor[document]()

// Validate node tags before Decode can coerce YAML numbers and booleans to strings.
func walk(file string, paths map[string]source, n *yaml.Node, path string, t reflect.Type) error {
	pos := source{file, n.Line, n.Column}
	paths[path] = pos
	fail := func(reason string) error { return fmt.Errorf("%s: %s: %s", pos, path, reason) }
	if n.Kind == yaml.AliasNode || n.ShortTag() == "!!null" {
		return fail("aliases and null are unsupported")
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() == reflect.Interface {
		switch n.ShortTag() {
		case "!!str", "!!bool", "!!int", "!!float":
			if err := normalize(n); err != nil {
				return fail("expected a finite literal")
			}
			return nil
		case "!!map":
			t = reflect.TypeFor[map[string]any]()
		case "!!seq":
			t = reflect.TypeFor[[]any]()
		default:
			return fail("expected a literal, quote dates and timestamps")
		}
	}
	if t == reflect.TypeFor[schema.Grant]() && (n.ShortTag() == "!!seq" || n.Value == "*" && n.ShortTag() == "!!str") {
		val := *n
		if val.Kind == yaml.ScalarNode {
			item := val
			val = yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: []*yaml.Node{&item}, Line: n.Line, Column: n.Column}
		}
		*n = yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Line: n.Line, Column: n.Column, Content: []*yaml.Node{{Kind: yaml.ScalarNode, Tag: "!!str", Value: "allow"}, &val}}
	}
	switch t.Kind() {
	case reflect.Struct, reflect.Map:
		if n.Kind != yaml.MappingNode || n.ShortTag() != "!!map" {
			return fail("expected a mapping")
		}
		seen := map[string]bool{}
		for i := 0; i < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			key := k.Value
			sub := key
			if path != "" {
				sub = path + "." + key
			}
			loc := source{file, k.Line, k.Column}
			if k.ShortTag() != "!!str" || key == "" || seen[key] {
				return fmt.Errorf("%s: %s: invalid or duplicate key", loc, sub)
			}
			seen[key] = true
			var field reflect.Type
			if t.Kind() == reflect.Map {
				field = t.Elem()
			} else {
				for j := 0; j < t.NumField(); j++ {
					f := t.Field(j)
					if strings.ToLower(f.Name) == key {
						field = f.Type
						break
					}
				}
				if field == nil {
					return fmt.Errorf("%s: %s: unknown key", loc, sub)
				}
			}
			if err := walk(file, paths, v, sub, field); err != nil {
				return err
			}
		}
	case reflect.Slice:
		if n.Kind != yaml.SequenceNode || n.ShortTag() != "!!seq" {
			return fail("expected a list")
		}
		if t == reflect.TypeFor[[]schema.Stage]() {
			if err := routes(file, n, path); err != nil {
				return err
			}
		}
		for i, c := range n.Content {
			if err := walk(file, paths, c, fmt.Sprintf("%s[%d]", path, i), t.Elem()); err != nil {
				return err
			}
		}
	case reflect.String:
		if n.ShortTag() != "!!str" || n.Value == "" {
			return fail("expected a nonempty string")
		}
	case reflect.Int:
		if n.ShortTag() != "!!int" {
			return fail("expected an integer")
		}
	case reflect.Bool:
		if n.ShortTag() != "!!bool" {
			return fail("expected a boolean")
		}
	case reflect.Float64:
		if n.ShortTag() != "!!float" && n.ShortTag() != "!!int" {
			return fail("expected a number")
		}
	default:
		return fail("unsupported type")
	}
	return nil
}

func routes(file string, list *yaml.Node, path string) error {
	ids := make([]string, len(list.Content))
	for i, s := range list.Content {
		if s.Kind != yaml.MappingNode {
			continue
		}
		for j := 0; j < len(s.Content); j += 2 {
			if s.Content[j].Value == "id" {
				ids[i] = s.Content[j+1].Value
			}
		}
	}
	for i, s := range list.Content {
		if s.Kind != yaml.MappingNode {
			continue
		}
		for j := 0; j < len(s.Content); j += 2 {
			key, n := s.Content[j].Value, s.Content[j+1]
			if (key != "to" && key != "from") || n.ShortTag() != "!!str" {
				continue
			}
			targets := []string{}
			switch {
			case n.Value == "free":
				for k, id := range ids {
					if k != i {
						targets = append(targets, id)
					}
				}
			case key == "to" && n.Value == "next" && i+1 < len(ids):
				targets = append(targets, ids[i+1])
			case key == "to" && n.Value == "previous" && i > 0:
				targets = append(targets, ids[i-1])
			default:
				return fmt.Errorf("%s:%d:%d: %s[%d].%s: invalid route or missing neighbor", file, n.Line, n.Column, path, i, key)
			}
			line, column := n.Line, n.Column
			if err := n.Encode(targets); err != nil {
				return err
			}
			n.Line, n.Column = line, column
		}
	}
	return nil
}
