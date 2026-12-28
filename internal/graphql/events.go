package graphql

import (
	"errors"
	"maps"
	"slices"
	"strconv"
	"time"

	g "github.com/ccbrown/api-fu/graphql"
	"github.com/crumbleerp/flow/event"
	"github.com/crumbleerp/flow/internal/engine"
)

func envelope(e event.Event) object {
	out := object{
		"id": string(e.ID), "cursor": strconv.FormatInt(int64(e.Cursor), 10), "name": e.Name,
		"operation": string(e.Operation), "ordinal": e.Ordinal, "actor": e.Actor,
		"created": e.Created.UTC().Format(time.RFC3339Nano), "payload": e.Payload,
	}
	if e.Attachment != "" {
		out["attachment"] = string(e.Attachment)
	}
	if e.Comment != "" {
		out["comment"] = string(e.Comment)
	}
	if e.Record != "" {
		out["record"] = string(e.Record)
		if e.Relation != "" {
			out["relation"] = string(e.Relation)
		} else if e.Comment == "" && e.Attachment == "" {
			out["version"] = e.Version
		}
	}
	for k, v := range map[string]string{"board": e.Board, "stage": e.Stage, "placement": string(e.Placement), "visit": string(e.Visit)} {
		if v != "" {
			out[k] = v
		}
	}
	return out
}

func options(a object) (event.Options, error) {
	f := event.Filter{Name: "*", Board: text(a["board"]), Stage: text(a["stage"]), Field: text(a["field"])}
	if a["name"] != nil {
		f.Name = text(a["name"])
	}
	for k, id := range map[string]*event.ID{"record": &f.Record, "placement": &f.Placement, "visit": &f.Visit} {
		if a[k] != nil {
			if text(a[k]) == "" {
				return event.Options{}, errors.New("expected UUID filter")
			}
			*id = event.ID(text(a[k]))
		}
	}
	o := event.Options{Filter: f, Attempts: 1}
	if v := a["after"]; v != nil {
		n, err := strconv.ParseInt(text(v), 10, 64)
		if err != nil || n < 0 {
			return o, errors.New("expected a nonnegative cursor string")
		}
		cursor := event.Cursor(n)
		o.After = &cursor
	}
	return o, o.Validate()
}

func events(def *g.SchemaDefinition, app *engine.App, cat engine.Catalog) {
	t := &g.ObjectType{Name: "Event", Description: "Committed Flow event projected for the current session.", Fields: fields{
		"id":         prop("id", required(g.IDType), "Stable event UUID for deduplication."),
		"cursor":     prop("cursor", required(g.StringType), "Exclusive resume cursor as a decimal string."),
		"name":       prop("name", required(g.StringType), "System or domain event name."),
		"operation":  prop("operation", g.IDType, "History operation UUID."),
		"ordinal":    prop("ordinal", g.IntType, "One-based position in the operation."),
		"actor":      prop("actor", g.StringType, "Actor at commit."),
		"created":    prop("created", g.StringType, "UTC timestamp in RFC 3339 format."),
		"payload":    prop("payload", jsonType, "Redacted change object for restricted roles."),
		"attachment": prop("attachment", g.IDType, "Attachment UUID on file events."), "comment": prop("comment", g.IDType, "Message UUID for discussion events."),
		"relation":  prop("relation", g.IDType, "Relation UUID on link creation and removal."),
		"record":    prop("record", g.IDType, "Shared record UUID, absent for credential events."),
		"version":   prop("version", g.IntType, "Committed record version if applicable."),
		"placement": prop("placement", g.IDType, "Placement at emission."),
		"visit":     prop("visit", g.IDType, "Portal group UUID."),
		"board":     prop("board", g.StringType, "Board at emission."),
		"stage":     prop("stage", g.StringType, "Stage at emission."),
	}}
	params := args{
		"after":     input(g.StringType, "Exclusive decimal cursor. Replay starts at zero, live defaults to the tail."),
		"name":      input(g.StringType, "Dotted name, prefix.* or * (default)."),
		"record":    input(g.IDType, "Shared record UUID."),
		"stage":     input(g.StringType, "Stage at emission."),
		"field":     input(g.StringType, "Shared field key for field.changed."),
		"placement": input(g.IDType, "Placement UUID."),
		"visit":     input(g.IDType, "Portal visit UUID."),
	}
	var boards []string
	for _, key := range slices.Sorted(maps.Keys(cat.Boards)) {
		if cat.Boards[key].Actions["events"] {
			boards = append(boards, key)
		}
	}
	if len(boards) > 0 {
		params["board"] = input(enum("EventBoard", boards), "Board at emission.")
	}
	replay := maps.Clone(params)
	replay["limit"] = input(g.IntType, "Maximum visible events, 1 to 1000. Default 100.")
	def.Query.Fields["events"] = &g.FieldDefinition{Description: "Replay committed events in cursor order.", Type: list(t), Arguments: replay, Cost: pageCost, Resolve: func(c g.FieldContext) (any, error) {
		o, err := options(c.Arguments)
		if err != nil {
			return nil, err
		}
		var after event.Cursor
		if o.After != nil {
			after = *o.After
		}
		limit := integer(c.Arguments["limit"])
		if c.Arguments["limit"] != nil && (limit < 1 || limit > 1000) {
			return nil, invalidLimit
		}
		page, err := app.Events(c.Context, o.Filter, after, limit)
		if err != nil {
			return nil, public(err)
		}
		out := make([]object, 0, len(page))
		for _, e := range page {
			out = append(out, envelope(e))
		}
		return out, nil
	}}
	def.Subscription = &g.ObjectType{Name: "Subscription", Fields: fields{
		"events": {Type: required(t), Description: "Follow visible events over server-sent events.", Arguments: params, Resolve: func(c g.FieldContext) (any, error) {
			if c.IsSubscribe {
				return options(c.Arguments)
			}
			return c.Object, nil
		}},
	}}
}
