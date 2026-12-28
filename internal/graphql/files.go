package graphql

import (
	g "github.com/ccbrown/api-fu/graphql"
	"github.com/crumbleerp/flow/internal/engine"
)

func metadata(f engine.File) object {
	return object{"id": string(f.ID), "name": f.Name, "type": f.Type, "author": f.Author, "size": f.Size}
}
func signed(t engine.Ticket, err error) (any, error) {
	if err != nil {
		return nil, public(err)
	}
	return object{"id": string(t.ID), "url": t.URL}, nil
}
func files(app *engine.App, cat engine.Catalog, q, m fields) {
	card := cat.Admin
	for _, b := range cat.Boards {
		card = card || b.Actions["files"]
	}
	if !card && !cat.Discuss {
		return
	}
	id, str, num := required(g.IDType), required(g.StringType), required(g.IntType)
	file := &g.ObjectType{Name: "File", Description: "Verified file metadata.", Fields: fields{
		"id": prop("id", id, "Attachment UUID."), "name": prop("name", str, "Display filename."), "size": prop("size", num, "Bytes."), "author": prop("author", str, "Uploader."), "type": prop("type", str, "MIME type."),
	}}
	ticket := &g.ObjectType{Name: "Ticket", Description: "Private transfer capability.", Fields: fields{"id": prop("id", id, "Attachment UUID."), "url": prop("url", str, "Temporary signed URL. Keep private.")}}
	kinds := []string{}
	if cat.Discuss {
		kinds = append(kinds, "instance", "service", "record", "placement")
	}
	if card {
		kinds = append(kinds, "card")
	}
	target := &g.InputObjectType{Name: "FileScope", Fields: args{"type": input(required(enum("FileScopeKind", kinds)), "Direct card or thread scope."), "id": input(g.IDType, "Required except for instance.")}}
	key := args{"id": input(id, "Attachment UUID.")}
	m["upload"] = &g.FieldDefinition{Type: ticket, Description: "Reserve a ten-minute PUT.", Cost: g.FieldResolverCost(100), Arguments: args{
		"scope": input(required(target), "Intended owner."), "name": input(str, "Display filename."), "type": input(str, "Lowercase MIME type."), "size": input(num, "Exact bytes, 1 to 104857600."),
	}, Resolve: func(c g.FieldContext) (any, error) {
		a := c.Arguments
		s := a["scope"].(object)
		return signed(app.Upload(c.Context, engine.Upload{Scope: engine.Scope{Type: text(s["type"]), ID: text(s["id"])}, Name: text(a["name"]), Type: text(a["type"]), Size: integer(a["size"])}))
	}}
	m["confirm"] = &g.FieldDefinition{Type: file, Description: "Verify and promote an upload.", Arguments: key, Cost: g.FieldResolverCost(500), Resolve: func(c g.FieldContext) (any, error) {
		f, err := app.Confirm(c.Context, engine.ID(text(c.Arguments["id"])))
		if err != nil {
			return nil, public(err)
		}
		return metadata(f), nil
	}}
	q["download"] = &g.FieldDefinition{Type: ticket, Description: "Sign a five-minute private GET.", Arguments: key, Cost: g.FieldResolverCost(100), Resolve: func(c g.FieldContext) (any, error) {
		return signed(app.Download(c.Context, engine.ID(text(c.Arguments["id"]))))
	}}
	q["file"] = &g.FieldDefinition{Type: file, Description: "Metadata for a visible attachment.", Arguments: key, Cost: g.FieldResolverCost(50), Resolve: func(c g.FieldContext) (any, error) {
		f, err := app.File(c.Context, engine.ID(text(c.Arguments["id"])))
		if err != nil {
			return nil, public(err)
		}
		return metadata(f), nil
	}}
	if !card {
		return
	}
	q["files"] = &g.FieldDefinition{Type: list(file), Description: "Direct card files in UUID order.", Cost: pageCost, Arguments: args{
		"record": input(id, "Record UUID."), "limit": input(g.IntType, "1–1000, default 100."), "after": input(g.IDType, "Exclusive attachment UUID."),
	}, Resolve: func(c g.FieldContext) (any, error) {
		a := c.Arguments
		limit := integer(a["limit"])
		if a["limit"] != nil && (limit < 1 || limit > 1000) {
			return nil, invalidLimit
		}
		page, err := app.Files(c.Context, engine.ID(text(a["record"])), engine.ID(text(a["after"])), limit)
		if err != nil {
			return nil, public(err)
		}
		out := make([]object, 0, len(page))
		for _, f := range page {
			out = append(out, metadata(f))
		}
		return out, nil
	}}
	m["deleteFile"] = &g.FieldDefinition{Type: g.IDType, Description: "Detach a direct card file.", Arguments: key, Cost: g.FieldResolverCost(100), Resolve: func(c g.FieldContext) (any, error) {
		key := text(c.Arguments["id"])
		if err := app.DeleteFile(c.Context, engine.ID(key)); err != nil {
			return nil, public(err)
		}
		return key, nil
	}}
}
