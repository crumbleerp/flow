package graphql

import (
	"context"

	g "github.com/ccbrown/api-fu/graphql"
	"github.com/crumbleerp/flow/internal/engine"
	"github.com/crumbleerp/flow/schema"
)

func writeArgs() args {
	return args{"id": input(required(g.IDType), "Shared record UUID."), "version": input(required(g.IntType), "Expected record version.")}
}

func (b board) patch(prefix string, columns map[string]schema.Field) g.Type {
	attrs := args{}
	for k, f := range columns {
		attrs[k] = input(b.types[k], "Set "+k+" ("+f.Type+").")
	}
	return &g.InputObjectType{Name: prefix + "_" + b.id, Fields: attrs}
}

func (b board) mutations(m fields) {
	for _, action := range []string{"create", "edit", "move", "attach"} {
		if !b.spec.Actions[action] {
			continue
		}
		params := writeArgs()
		switch action {
		case "create":
			params = args{"stage": input(b.stage, "Creation stage. Defaults to the initial stage.")}
			if b.spec.Actions["link"] {
				params["parent"] = input(g.IDType, "Create as a subtask of this record UUID.")
			}
			if len(b.spec.Create) > 0 {
				params["fields"] = input(b.patch("Create", b.spec.Create), "Initial values. Omitted fields use configured defaults.")
			}
		case "edit":
			if len(b.spec.Edit) == 0 {
				continue
			}
			params["fields"] = input(required(b.patch("Edit", b.spec.Edit)), "Patch values. Null clears an optional field.")
		case "attach":
			params["stage"] = input(required(b.stage), "Stage accepting a new placement.")
		case "move":
			params["stage"] = input(b.stage, "Destination. Omit to reorder in place.")
			params["before"] = input(g.IDType, "Insert before this placement.")
			params["after"] = input(g.IDType, "Insert after this placement.")
			params["edge"] = input(enum("Edge_"+b.id, []string{"first", "last"}), "Absolute position. Use one anchor at most.")
		}
		m[action+"_"+b.id] = &g.FieldDefinition{Type: b.record, Arguments: params, Description: action + " a " + b.spec.Schema + " on " + b.id + ".", Cost: g.FieldResolverCost(100), Resolve: func(c g.FieldContext) (any, error) {
			a := c.Arguments
			id := engine.ID(text(a["id"]))
			version := int64(integer(a["version"]))
			stage := text(a["stage"])
			values, _ := a["fields"].(object)
			var rec engine.Record
			var err error
			switch action {
			case "create":
				if a["parent"] != nil && text(a["parent"]) == "" {
					return nil, public(engine.ErrRelation)
				}
				rec, err = b.records.Create(c.Context, engine.Create{Parent: engine.ID(text(a["parent"])), Stage: stage, Fields: values})
			case "edit":
				rec, err = b.records.Edit(c.Context, id, engine.Edit{Version: version, Fields: values})
			case "attach":
				rec, err = b.records.Attach(c.Context, id, engine.Attach{Stage: stage, Version: version})
			case "move":
				rec, err = b.records.Move(c.Context, id, engine.Move{Stage: stage, Version: version, Position: engine.Position{Before: engine.ID(text(a["before"])), After: engine.ID(text(a["after"])), Edge: text(a["edge"])}})
			}
			if err != nil {
				if action == "create" {
					return nil, writeError(err, b.spec.Create)
				}
				if action == "edit" {
					return nil, writeError(err, b.spec.Edit)
				}
				return nil, public(err)
			}
			return row(rec), nil
		}}
	}
}

func lifecycle(app *engine.App, m fields) {
	state := &g.ObjectType{Name: "State", Fields: fields{
		"id":      prop("id", g.IDType, "Shared record UUID."),
		"version": prop("version", g.IntType, "New record version."),
		"status":  prop("status", g.StringType, "active, archived or deleted."),
	}}
	for name, fn := range map[string]func(ctx context.Context, id engine.ID, version int64) (engine.State, error){"archive": app.Archive, "restore": app.Restore, "delete": app.Delete} {
		m[name] = &g.FieldDefinition{Type: state, Arguments: writeArgs(), Description: name + " the shared record across all boards.", Cost: g.FieldResolverCost(100), Resolve: func(c g.FieldContext) (any, error) {
			s, err := fn(c.Context, engine.ID(text(c.Arguments["id"])), int64(integer(c.Arguments["version"])))
			if err != nil {
				return nil, public(err)
			}
			return object{"id": string(s.ID), "version": s.Version, "status": s.Status}, nil
		}}
	}
}
