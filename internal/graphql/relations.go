package graphql

import (
	"context"
	"maps"
	"sync"

	g "github.com/ccbrown/api-fu/graphql"
	"github.com/crumbleerp/flow/internal/engine"
)

func edge(r engine.Relation, err error) (any, error) {
	if err != nil {
		return nil, public(err)
	}
	return object{"id": string(r.ID), "kind": r.Kind, "source": string(r.Source), "target": string(r.Target)}, nil
}

func relations(app *engine.App, cat engine.Catalog, q, m fields) (*g.InputObjectType, *g.FieldDefinition) {
	if len(cat.Boards) == 0 {
		return nil, nil
	}
	kind := enum("RelationKind", cat.Relations)
	t := &g.ObjectType{Name: "Relation", Description: "One canonical record link.", Fields: fields{
		"id":     prop("id", required(g.IDType), "Stable relation UUID for unlinking."),
		"kind":   prop("kind", required(kind), "Stored forward name."),
		"source": prop("source", required(g.IDType), "Canonical source record UUID."),
		"target": prop("target", required(g.IDType), "Canonical target record UUID."),
	}}
	anchor := input(required(g.IDType), "Anchor record UUID.")
	filter := &g.InputObjectType{Name: "Linked", Fields: args{"record": anchor, "kind": input(required(kind), "Direction from the anchor.")}}
	params := args{"kind": input(kind, "Direction to follow. Omit for all incident links."), "after": input(g.IDType, "Exclusive relation UUID."), "limit": input(g.IntType, "Visible links, 1–1000. Default 100.")}
	read := func(nested bool) *g.FieldDefinition {
		a := maps.Clone(params)
		if !nested {
			a["record"] = anchor
		}
		return &g.FieldDefinition{Type: list(t), Description: "Visible incident links in UUID order.", Arguments: a, Cost: pageCost, Resolve: func(c g.FieldContext) (any, error) {
			id := text(c.Arguments["record"])
			if nested {
				id = text(c.Object.(object)["id"])
			}
			in := engine.Links{Kind: text(c.Arguments["kind"]), After: engine.ID(text(c.Arguments["after"])), Limit: integer(c.Arguments["limit"])}
			if c.Arguments["limit"] != nil && (in.Limit < 1 || in.Limit > 1000) {
				return nil, invalidLimit
			}
			var page []engine.Relation
			var err error
			if row, ok := c.Object.(object); nested && ok && row["batch"] != nil {
				page, err = row["batch"].(*linkBatch).load(c.Context, app, engine.ID(id), in)
			} else {
				page, err = app.Relations(c.Context, engine.ID(id), in)
			}
			if err != nil {
				return nil, public(err)
			}
			out := make([]any, 0, len(page))
			for _, r := range page {
				v, _ := edge(r, nil)
				out = append(out, v)
			}
			return out, nil
		}}
	}
	q["relations"] = read(false)
	for _, b := range cat.Boards {
		if !b.Actions["link"] {
			continue
		}
		m["link"] = &g.FieldDefinition{Type: t, Description: "Connect two visible records.", Cost: g.FieldResolverCost(100), Arguments: args{
			"source": input(required(g.IDType), "Starting record UUID."), "kind": input(required(kind), "Direction from source."), "target": input(required(g.IDType), "Other record UUID."),
		}, Resolve: func(c g.FieldContext) (any, error) {
			a := c.Arguments
			return edge(app.Link(c.Context, engine.ID(text(a["source"])), text(a["kind"]), engine.ID(text(a["target"]))))
		}}
		m["unlink"] = &g.FieldDefinition{Type: t, Description: "Remove a link while keeping both records.", Cost: g.FieldResolverCost(100), Arguments: args{
			"id": input(required(g.IDType), "Relation UUID."),
		}, Resolve: func(c g.FieldContext) (any, error) {
			return edge(app.Unlink(c.Context, engine.ID(text(c.Arguments["id"]))))
		}}
		break
	}
	return filter, read(true)
}

// One lazy cache per result list. Aliases with different filters never share pages.
type linkBatch struct {
	mu    sync.Mutex
	ids   []string
	pages map[engine.Links]map[engine.ID][]engine.Relation
}

func (b *linkBatch) load(ctx context.Context, app *engine.App, id engine.ID, in engine.Links) ([]engine.Relation, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pages[in] == nil {
		pages, err := engine.RelationPages(ctx, app, b.ids, in)
		if err != nil {
			return nil, err
		}
		b.pages[in] = pages
	}
	return b.pages[in][id], nil
}
