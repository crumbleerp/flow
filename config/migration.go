package config

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Migration describes one transition from an installed revision.
type Migration struct {
	From       int
	Migrations []Step
}

type Step struct {
	Rename *Rename
	Fill   *Fill
	Move   *Move
}

type Rename struct{ Field, To string }
type Fill struct {
	Field string
	Value any
}
type Move struct{ Board, From, To string }

// LoadMigration applies the same strict YAML rules as Load, without includes.
func LoadMigration(file string) (Migration, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return Migration{}, err
	}
	var doc yaml.Node
	dec := yaml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&doc); err != nil {
		return Migration{}, fmt.Errorf("%s: invalid migration: %w", file, err)
	}
	if dec.Decode(new(yaml.Node)) != io.EOF {
		return Migration{}, fmt.Errorf("%s: expected a single YAML document", file)
	}
	var m Migration
	paths := map[string]source{}
	if err := walk(file, paths, doc.Content[0], "", reflect.TypeFor[Migration]()); err != nil {
		return Migration{}, err
	}
	if err := doc.Decode(&m); err != nil {
		return Migration{}, fmt.Errorf("%s: %w", file, err)
	}
	if m.From < 1 || len(m.Migrations) == 0 {
		return Migration{}, fmt.Errorf("%s: expected a positive from revision and nonempty migrations", paths[""])
	}
	for i, s := range m.Migrations {
		path := fmt.Sprintf("migrations[%d]", i)
		if err := s.validate(); err != nil {
			return Migration{}, fmt.Errorf("%s: %s: %w", paths[path], path, err)
		}
	}
	return m, nil
}

func (s Step) validate() error {
	valid := func(path string) bool {
		a, b, ok := strings.Cut(path, ".")
		return ok && a != "" && b != "" && !strings.Contains(b, ".")
	}
	switch {
	case s.Rename != nil && s.Fill == nil && s.Move == nil:
		if !valid(s.Rename.Field) || s.Rename.To == "" {
			return fmt.Errorf("rename requires field (schema.key) and to")
		}
	case s.Fill != nil && s.Rename == nil && s.Move == nil:
		if !valid(s.Fill.Field) || s.Fill.Value == nil {
			return fmt.Errorf("fill requires field (schema.key) and value")
		}
	case s.Move != nil && s.Rename == nil && s.Fill == nil:
		if s.Move.Board == "" || s.Move.From == "" || s.Move.To == "" || s.Move.From == s.Move.To {
			return fmt.Errorf("move requires board and distinct from and to stages")
		}
	default:
		return fmt.Errorf("expected exactly one of rename, fill or move")
	}
	return nil
}
