// Package graphql maps the active, permission-filtered Flow catalog to GraphQL.
package graphql

import (
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	g "github.com/ccbrown/api-fu/graphql"
	"github.com/ccbrown/api-fu/graphql/ast"
	"github.com/crumbleerp/flow/internal/engine"
	"github.com/crumbleerp/flow/schema"
)

type fields = map[string]*g.FieldDefinition
type args = map[string]*g.InputValueDefinition
type object = map[string]any

func required(t g.Type) g.Type { return g.NewNonNullType(t) }
func list(t g.Type) g.Type     { return g.NewListType(required(t)) }
func input(t g.Type, doc string) *g.InputValueDefinition {
	return &g.InputValueDefinition{Type: t, Description: doc}
}
func prop(key string, t g.Type, doc string) *g.FieldDefinition {
	return &g.FieldDefinition{Type: t, Description: doc, Resolve: func(c g.FieldContext) (any, error) {
		return c.Object.(object)[key], nil
	}}
}

var validName = regexp.MustCompile("^[A-Za-z_][A-Za-z_0-9]*$")

func enum(name string, values []string) *g.EnumType {
	e := &g.EnumType{Name: name, Values: map[string]*g.EnumValueDefinition{}}
	for _, v := range values {
		key := v
		if !validName.MatchString(key) || strings.HasPrefix(key, "__") || strings.HasPrefix(key, "Value_") || key == "null" || key == "true" || key == "false" {
			key = "Value_" + hex.EncodeToString([]byte(v))
		}
		e.Values[key] = &g.EnumValueDefinition{Value: v, Description: v}
	}
	return e
}

var jsonType = &g.ScalarType{Name: "JSON", Description: "JSON object. Supply input through a variable.",
	LiteralCoercion: func(ast.Value) any { return nil },
	VariableValueCoercion: func(v any) any {
		if m, ok := v.(object); ok {
			return m
		}
		return nil
	},
	ResultCoercion: func(v any) any { return v },
}

func fieldType(board, key string, f schema.Field) g.Type {
	switch f.Type {
	case "number":
		return g.FloatType
	case "boolean":
		return g.BooleanType
	case "object":
		return jsonType
	case "reference":
		return g.IDType
	case "array":
		return list(fieldType(board, key, schema.Field{Type: f.Items}))
	case "enum":
		return enum("Enum_"+strconv.Itoa(len(board))+"_"+board+"_"+key, f.Values)
	}
	return g.StringType
}

func output(v any) any {
	switch x := v.(type) {
	case json.Number:
		n, _ := x.Float64()
		return n
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = output(item)
		}
		return out
	}
	return v
}

type board struct {
	id      string
	spec    engine.Board
	records engine.Records
	stage   *g.EnumType
	record  *g.ObjectType
	types   map[string]g.Type
}

func newBoard(app *engine.App, id string, b engine.Board) board {
	x := board{id: id, spec: b, records: app.Records(id).Scoped(), stage: enum("Stage_"+id, b.Stages), types: map[string]g.Type{}}
	for _, columns := range []map[string]schema.Field{b.View, b.Create, b.Edit} {
		for k, f := range columns {
			if x.types[k] == nil {
				x.types[k] = fieldType(id, k, f)
			}
		}
	}
	attrs := fields{}
	for k, f := range b.View {
		attrs[k] = prop(k, x.types[k], b.Schema+"."+k+" ("+f.Type+"). Null when absent or hidden by row permissions.")
	}
	row := fields{
		"id":        prop("id", required(g.IDType), "Shared record UUID."),
		"version":   prop("version", required(g.IntType), "Current optimistic write version."),
		"stage":     prop("stage", required(x.stage), "Current stage on "+id+"."),
		"placement": prop("placement", required(g.IDType), "Active placement UUID for ordering."),
		"position":  prop("position", required(g.StringType), "Exact decimal position within the stage."),
	}
	if b.Portals {
		row["review"] = prop("review", reviewType, "Current portal visit and visible branches.")
	}
	if len(attrs) > 0 {
		row["fields"] = prop("fields", &g.ObjectType{Name: "Fields_" + id, Fields: attrs}, "Readable "+b.Schema+" values.")
	}
	x.record = &g.ObjectType{Name: "Record_" + id, Description: b.Schema + " placed on " + id + ".", Fields: row}
	return x
}

func row(rec engine.Record) object {
	p := rec.Placements[0]
	data := object{}
	for k, v := range rec.Fields {
		data[k] = output(v)
	}
	return object{"review": review(p.Review), "id": string(rec.ID), "version": rec.Version, "placement": string(p.ID), "stage": p.Stage, "position": p.Position, "fields": data}
}

func build(app *engine.App, cat engine.Catalog) (*g.Schema, error) {
	q := fields{"revision": {Type: required(g.IDType), Description: "Applied YAML configuration revision.", Resolve: func(g.FieldContext) (any, error) { return strconv.FormatInt(cat.Revision, 10), nil }}}
	m := fields{}
	if cat.Discuss {
		comments(app, q, m)
	}
	files(app, cat, q, m)
	linked, links := relations(app, cat, q, m)
	for id, b := range cat.Boards {
		x := newBoard(app, id, b)
		x.record.Fields["relations"] = links
		x.queries(q, linked)
		x.mutations(m)
	}
	if cat.Admin {
		lifecycle(app, m)
	}
	def := &g.SchemaDefinition{Query: &g.ObjectType{Name: "Query", Fields: q}, Directives: map[string]*g.DirectiveDefinition{"skip": g.SkipDirective, "include": g.IncludeDirective}}
	if len(m) > 0 {
		def.Mutation = &g.ObjectType{Name: "Mutation", Fields: m}
	}
	if cat.Events {
		events(def, app, cat)
	}
	return g.NewSchema(def)
}
