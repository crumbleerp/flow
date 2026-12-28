// Package config compiles Flow YAML files into validated definitions.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/crumbleerp/flow/schema"
	"go.yaml.in/yaml/v3"
)

type source struct {
	file         string
	line, column int
}

func (s source) String() string { return fmt.Sprintf("%s:%d:%d", s.file, s.line, s.column) }

type loader struct {
	paths map[string]source
	seen  map[string]bool
	def   schema.Definition
}
type document struct {
	Storage   *schema.Storage
	Relations map[string]schema.Relation
	Version   int
	Include   []string
	Schemas   map[string]schema.Schema
	Boards    map[string]schema.Board
	Roles     map[string]schema.Role
	Services  map[string]schema.Service
}

// Load reads a root file and its includes. Paths are relative to the including file.
func Load(file string) (schema.Definition, error) {
	l := loader{paths: map[string]source{}, seen: map[string]bool{}, def: schema.Definition{Version: 1, Relations: map[string]schema.Relation{}, Roles: map[string]schema.Role{}, Services: map[string]schema.Service{}, Schemas: map[string]schema.Schema{}, Boards: map[string]schema.Board{}}}
	if err := l.read(file, true); err != nil {
		return schema.Definition{}, err
	}
	if err := l.def.Validate(); err != nil {
		var e *schema.Error
		if errors.As(err, &e) {
			return schema.Definition{}, l.at(e.Path, err)
		}
		return schema.Definition{}, err
	}
	return l.def, nil
}

func (l *loader) at(path string, err error) error {
	for {
		if pos, ok := l.paths[path]; ok {
			return fmt.Errorf("%s: %w", pos, err)
		}
		i := strings.LastIndexAny(path, ".[")
		if i < 0 {
			path = ""
		} else {
			path = path[:i]
		}
	}
}

func (l *loader) read(file string, root bool) error {
	real, err := filepath.EvalSymlinks(file)
	if err != nil {
		return err
	}
	real, err = filepath.Abs(real)
	if err != nil {
		return err
	}
	if l.seen[real] {
		return fmt.Errorf("%s: repeated or cyclic include", file)
	}
	l.seen[real] = true
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		return fmt.Errorf("%s: invalid YAML: %w", file, err)
	}
	if err := dec.Decode(new(yaml.Node)); err != io.EOF {
		return fmt.Errorf("%s: expected a single YAML document", file)
	}
	var cfg document
	cfg.Version = 1
	paths := map[string]source{}
	if err := walk(file, paths, doc.Content[0], "", documentType); err != nil {
		return err
	}
	if err := doc.Decode(&cfg); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	if root {
		l.def.Version = cfg.Version
		l.paths[""] = paths[""]
	} else if pos, ok := paths["version"]; ok {
		return fmt.Errorf("%s: version belongs in the root", pos)
	}
	for _, path := range slices.Sorted(maps.Keys(paths)) {
		pos := paths[path]
		if path == "" || path == "include" || strings.HasPrefix(path, "include[") {
			continue
		}
		if path == "schemas" || path == "boards" || path == "roles" || path == "services" || path == "relations" {
			if _, ok := l.paths[path]; ok {
				continue
			}
		}
		if prev, ok := l.paths[path]; ok {
			return fmt.Errorf("%s: duplicate %s (first at %s)", pos, path, prev)
		}
		l.paths[path] = pos
	}
	if cfg.Storage != nil {
		l.def.Storage = cfg.Storage
	}
	maps.Copy(l.def.Relations, cfg.Relations)
	maps.Copy(l.def.Roles, cfg.Roles)
	maps.Copy(l.def.Services, cfg.Services)
	for k, v := range cfg.Schemas {
		l.def.Schemas[k] = v
	}
	for k, v := range cfg.Boards {
		l.def.Boards[k] = v
	}
	for i, pattern := range cfg.Include {
		pos := paths[fmt.Sprintf("include[%d]", i)]
		if !filepath.IsLocal(pattern) {
			return fmt.Errorf("%s: include must be a local path", pos)
		}
		matches, err := filepath.Glob(filepath.Join(filepath.Dir(file), pattern))
		if err != nil || len(matches) == 0 {
			return fmt.Errorf("%s: invalid or unmatched include %q", pos, pattern)
		}
		for _, child := range matches {
			if err := l.read(child, false); err != nil {
				return fmt.Errorf("%s: include: %w", pos, err)
			}
		}
	}
	return nil
}

func normalize(n *yaml.Node) error {
	var value any
	if err := n.Decode(&value); err != nil {
		return err
	}
	_, err := json.Marshal(value)
	return err
}
