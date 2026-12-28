package graphql

import (
	"maps"
	"time"

	g "github.com/ccbrown/api-fu/graphql"
	"github.com/crumbleerp/flow/internal/engine"
)

func message(c engine.Comment) object {
	parts := []object{}
	for _, p := range c.Content {
		part := object{"type": p.Type}
		if p.Type == "text" {
			part["text"] = p.Text
		} else if p.Attachment != "" {
			part["attachment"] = string(p.Attachment)
		} else {
			part["identity"] = string(p.Identity)
		}
		parts = append(parts, part)
	}
	reactions := []object{}
	for _, r := range c.Reactions {
		reactions = append(reactions, object{"symbol": r.Symbol, "mine": r.Mine, "count": r.Count})
	}
	scope := object{"type": c.Scope.Type}
	if c.Scope.ID != "" {
		scope["id"] = c.Scope.ID
	}
	out := object{"scope": scope, "id": string(c.ID), "root": string(c.Root), "created": c.Created.UTC().Format(time.RFC3339Nano), "actor": c.Actor, "version": c.Version, "content": parts, "reactions": reactions, "pinned": c.Pinned, "resolved": c.Resolved, "deleted": c.Deleted, "replies": c.Replies}
	if c.Parent != "" {
		out["parent"] = string(c.Parent)
	}
	return out
}

func comments(app *engine.App, q, m fields) {
	str, id, flag, num := required(g.StringType), required(g.IDType), required(g.BooleanType), required(g.IntType)
	kind := required(enum("ScopeKind", []string{"instance", "service", "record", "placement"}))
	part := required(enum("PartKind", []string{"text", "mention", "image", "audio", "video", "file"}))
	scope := &g.ObjectType{Name: "CommentScope", Fields: fields{
		"type": prop("type", kind, "Inherited thread scope."), "id": prop("id", g.IDType, "Scope target except for instance."),
	}}
	content := &g.ObjectType{Name: "CommentPart", Fields: fields{
		"type": prop("type", part, "Ordered content kind."), "text": prop("text", g.StringType, "Text body."), "attachment": prop("attachment", g.IDType, "Media attachment UUID."), "identity": prop("identity", g.IDType, "Mentioned identity UUID."),
	}}
	reaction := &g.ObjectType{Name: "Reaction", Fields: fields{
		"symbol": prop("symbol", str, "Reaction symbol."), "count": prop("count", num, "Distinct participants."), "mine": prop("mine", flag, "Current actor reacted."),
	}}
	t := &g.ObjectType{Name: "Comment", Description: "One message or deleted placeholder.", Fields: fields{
		"id": prop("id", id, "Message UUID."), "scope": prop("scope", scope, "Visibility boundary."), "root": prop("root", id, "Thread root UUID."), "parent": prop("parent", g.IDType, "Direct parent UUID."),
		"actor": prop("actor", str, "Author."), "created": prop("created", str, "RFC3339 timestamp."), "version": prop("version", num, "Expected edit or delete version."),
		"pinned": prop("pinned", flag, "Pinned root."), "resolved": prop("resolved", flag, "Closed root."), "deleted": prop("deleted", flag, "Content removed."),
		"content": prop("content", list(content), "Ordered message parts."), "reactions": prop("reactions", list(reaction), "Reaction groups."), "replies": prop("replies", num, "Direct reply count."),
	}}
	target := args{
		"scope":  input(&g.InputObjectType{Name: "ScopeInput", Fields: args{"type": input(kind, "Scope kind."), "id": input(g.IDType, "Required except for instance.")}}, "Root scope. Omit when replying."),
		"parent": input(g.IDType, "Parent UUID for direct replies. Omit for roots."),
	}
	address := func(a object) (engine.Scope, engine.ID, error) {
		s, ok := a["scope"].(object)
		parent := text(a["parent"])
		if ok == (parent != "") || a["parent"] != nil && parent == "" {
			return engine.Scope{}, "", public(engine.ErrComment)
		}
		return engine.Scope{Type: text(s["type"]), ID: text(s["id"])}, engine.ID(parent), nil
	}
	page := maps.Clone(target)
	page["limit"] = input(g.IntType, "Page size 1–1000, default 100.")
	page["after"] = input(g.IDType, "Exclusive comment UUID.")
	q["comments"] = &g.FieldDefinition{Type: list(t), Arguments: page, Cost: pageCost, Description: "Page roots by scope or replies by parent.", Resolve: func(c g.FieldContext) (any, error) {
		a := c.Arguments
		scope, parent, err := address(a)
		if err != nil {
			return nil, err
		}
		limit := integer(a["limit"])
		if a["limit"] != nil && (limit < 1 || limit > 1000) {
			return nil, invalidLimit
		}
		rows, err := app.Comments(c.Context, engine.Comments{Scope: scope, Parent: parent, Limit: limit, After: engine.ID(text(a["after"]))})
		if err != nil {
			return nil, public(err)
		}
		out := make([]object, 0, len(rows))
		for _, row := range rows {
			out = append(out, message(row))
		}
		return out, nil
	}}
	body := input(required(list(&g.InputObjectType{Name: "PartInput", Fields: args{
		"type": input(part, "Part kind."), "text": input(g.StringType, "Text part only."), "attachment": input(g.IDType, "Confirmed media in this exact scope."), "identity": input(g.IDType, "Mention part only."),
	}})), "One to 64 ordered parts.")
	target["content"] = body
	key := input(id, "Comment UUID.")
	version := input(num, "Expected version.")
	value := input(flag, "Desired state.")
	for op, params := range map[string]args{
		"post": target, "editComment": {"id": key, "version": version, "content": body}, "deleteComment": {"id": key, "version": version},
		"pin": {"id": key, "value": value}, "resolve": {"id": key, "value": value}, "react": {"id": key, "symbol": input(str, "Reaction symbol."), "value": value},
	} {
		m[op] = &g.FieldDefinition{Type: t, Description: "Discussion operation " + op + ". Returns the updated message.", Arguments: params, Cost: g.FieldResolverCost(100), Resolve: func(c g.FieldContext) (any, error) {
			a := c.Arguments
			id := engine.ID(text(a["id"]))
			value, _ := a["value"].(bool)
			var parts []engine.Part
			for _, raw := range array(a["content"]) {
				p, _ := raw.(object)
				parts = append(parts, engine.Part{Attachment: engine.ID(text(p["attachment"])), Type: text(p["type"]), Text: text(p["text"]), Identity: engine.ID(text(p["identity"]))})
			}
			var result engine.Comment
			var err error
			switch op {
			case "post":
				scope, parent, e := address(a)
				if e != nil {
					return nil, e
				}
				result, err = app.Post(c.Context, engine.Post{Scope: scope, Parent: parent, Content: parts})
			case "editComment":
				result, err = app.EditComment(c.Context, id, integer(a["version"]), parts)
			case "deleteComment":
				result, err = app.DeleteComment(c.Context, id, integer(a["version"]))
			case "pin":
				result, err = app.Pin(c.Context, id, value)
			case "resolve":
				result, err = app.Resolve(c.Context, id, value)
			case "react":
				result, err = app.React(c.Context, id, text(a["symbol"]), value)
			}
			if err != nil {
				return nil, public(err)
			}
			return message(result), nil
		}}
	}
}
