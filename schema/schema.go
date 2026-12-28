// Package schema validates Flow definitions independently of YAML and PostgreSQL.
package schema

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
)

type Definition struct {
	Storage   *Storage            `json:",omitempty"`
	Relations map[string]Relation `json:",omitempty"`
	Version   int
	Schemas   map[string]Schema
	Boards    map[string]Board
	Roles     map[string]Role    `json:",omitempty"`
	Services  map[string]Service `json:",omitempty"`
}

type Schema struct {
	Fields  map[string]Field
	Indexes []Index
}

type Index struct {
	Fields []string
	Unique bool
}

type Error struct {
	Path   string
	Reason string
}

func (e *Error) Error() string          { return e.Path + ": " + e.Reason }
func invalid(path, reason string) error { return &Error{path, reason} }

var name = regexp.MustCompile("^[a-z][a-z0-9_]{0,62}$")

func (d Definition) Validate() error {
	if d.Storage != nil {
		if err := d.Storage.S3.validate(); err != nil {
			return err
		}
	}
	if d.Version != 1 {
		return invalid("version", "only version 1 is supported")
	}
	if len(d.Schemas) == 0 {
		return invalid("schemas", "at least one schema is required")
	}
	for _, id := range slices.Sorted(maps.Keys(d.Schemas)) {
		path := "schemas." + id
		if !name.MatchString(id) {
			return invalid(path, "invalid schema name")
		}
		if err := d.Schemas[id].validate(path, d.Schemas); err != nil {
			return err
		}
	}
	for _, id := range slices.Sorted(maps.Keys(d.Boards)) {
		path := "boards." + id
		if !name.MatchString(id) {
			return invalid(path, "invalid board name")
		}
		if err := d.Boards[id].validate(path, d.Schemas); err != nil {
			return err
		}
	}
	if err := d.access(); err != nil {
		return err
	}
	if err := d.relations(); err != nil {
		return err
	}
	return d.portals()
}

func (s Schema) validate(path string, all map[string]Schema) error {
	if len(s.Fields) == 0 {
		return invalid(path+".fields", "at least one field is required")
	}
	for _, id := range slices.Sorted(maps.Keys(s.Fields)) {
		p := path + ".fields." + id
		if !name.MatchString(id) || id == "id" || id == "schema" || slices.Contains([]string{"ctid", "xmin", "xmax", "tableoid", "cmin", "cmax"}, id) {
			return invalid(p, "invalid or reserved field name")
		}
		if err := s.Fields[id].validate(p, all); err != nil {
			return err
		}
	}
	for i, index := range s.Indexes {
		p := fmt.Sprintf("%s.indexes[%d].fields", path, i)
		if len(index.Fields) == 0 || len(index.Fields) > 32 {
			return invalid(p, "expected 1 to 32 fields")
		}
		for j, k := range index.Fields {
			if _, ok := s.Fields[k]; !ok || slices.Contains(index.Fields[:j], k) {
				return invalid(fmt.Sprintf("%s[%d]", p, j), "unknown or repeated index field")
			}
		}
		for _, prev := range s.Indexes[:i] {
			if slices.Equal(prev.Fields, index.Fields) {
				return invalid(p, "duplicate index")
			}
		}
	}
	return nil
}
