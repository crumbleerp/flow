package migration

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/crumbleerp/flow/schema"
	"github.com/jackc/pgx/v5"
)

func column(id string) string { return pgx.Identifier{id}.Sanitize() }
func table(id string) string  { return pgx.Identifier{"data", id}.Sanitize() }
func literal(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func sqlType(kind string) string {
	switch kind {
	case "number":
		return "numeric"
	case "boolean":
		return "boolean"
	case "date":
		return "date"
	case "datetime":
		return "timestamptz"
	case "object":
		return "jsonb"
	case "reference":
		return "uuid"
	default:
		return "text"
	}
}

func field(key string, f schema.Field) string {
	id := column(key)
	typ := sqlType(f.Type)
	if f.Type == "array" {
		typ = sqlType(f.Items) + "[]"
	}
	def := id + " " + typ
	if f.Required {
		def += " NOT NULL"
	}
	if f.Min != nil {
		def += " CHECK (" + id + " >= " + strconv.FormatFloat(*f.Min, 'g', -1, 64) + ")"
	}
	if f.Type == "enum" {
		var allowed []string
		for _, value := range f.Values {
			allowed = append(allowed, literal(value))
		}
		def += " CHECK (" + id + " IN (" + strings.Join(allowed, ", ") + "))"
	}
	if f.Type == "object" {
		def += " CHECK (jsonb_typeof(" + id + ") = 'object')"
	}
	return def
}

func create(id string, s schema.Schema) string {
	cols := []string{"id uuid PRIMARY KEY", "schema text GENERATED ALWAYS AS (" + literal(id) + "::text) STORED", "FOREIGN KEY (id, schema) REFERENCES flow.records (id, schema)"}
	for _, k := range slices.Sorted(maps.Keys(s.Fields)) {
		cols = append(cols, field(k, s.Fields[k]))
	}
	return "CREATE TABLE " + table(id) + " (\n  " + strings.Join(cols, ",\n  ") + "\n)"
}

func index(id string, idx schema.Index) string {
	prefix := "CREATE INDEX"
	if idx.Unique {
		prefix = "CREATE UNIQUE INDEX"
	}
	var keys []string
	for _, key := range idx.Fields {
		keys = append(keys, column(key))
	}
	return prefix + " ON " + table(id) + " (" + strings.Join(keys, ", ") + ")"
}

func changes(old, next schema.Definition) ([]string, error) {
	prior, nextLinks := old.Links(), next.Links()
	for _, id := range slices.Sorted(maps.Keys(prior)) {
		if nextLinks[id] != prior[id] {
			return nil, fmt.Errorf("relations.%s: changing or removing a relation requires explicit migration", id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(old.Boards)) {
		b, ok := next.Boards[id]
		if !ok || !same(old.Boards[id], b) {
			return nil, fmt.Errorf("boards.%s: changing or removing a board requires explicit migration", id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(old.Schemas)) {
		prev := old.Schemas[id]
		s, ok := next.Schemas[id]
		if !ok {
			return nil, fmt.Errorf("schemas.%s: removal requires explicit migration", id)
		}
		for _, key := range slices.Sorted(maps.Keys(prev.Fields)) {
			if !same(prev.Fields[key], s.Fields[key]) {
				return nil, fmt.Errorf("schemas.%s.fields.%s: change or removal requires explicit migration", id, key)
			}
		}
		if len(s.Indexes) < len(prev.Indexes) || !slices.EqualFunc(prev.Indexes, s.Indexes[:len(prev.Indexes)], same[schema.Index]) {
			return nil, fmt.Errorf("schemas.%s.indexes: only appending indexes is supported", id)
		}
	}
	var tables, refs, indexes []string
	for _, id := range slices.Sorted(maps.Keys(next.Schemas)) {
		s := next.Schemas[id]
		prev, exists := old.Schemas[id]
		if !exists {
			tables = append(tables, create(id, s))
		}
		for _, key := range slices.Sorted(maps.Keys(s.Fields)) {
			if _, ok := prev.Fields[key]; ok {
				continue
			}
			f := s.Fields[key]
			if exists {
				if f.Required {
					return nil, fmt.Errorf("schemas.%s.fields.%s: adding a required field needs a backfill", id, key)
				}
				tables = append(tables, "ALTER TABLE "+table(id)+" ADD COLUMN "+field(key, f))
			}
			if f.Type == "reference" {
				refs = append(refs, "ALTER TABLE "+table(id)+" ADD FOREIGN KEY ("+column(key)+") REFERENCES "+table(f.Target)+" (id)")
			}
		}
		for _, idx := range s.Indexes[len(prev.Indexes):] {
			indexes = append(indexes, index(id, idx))
		}
	}
	return slices.Concat(tables, refs, indexes), nil
}
