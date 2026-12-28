package engine_test

import (
	"testing"

	"github.com/crumbleerp/flow"
	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/internal/migration"
	"github.com/crumbleerp/flow/schema"
)

func TestEndpointPages(t *testing.T) {
	a, c := setup(t)
	ctx := t.Context()
	d, err := config.Load("../../examples/sales/relations.yaml")
	if err != nil {
		t.Fatal(err)
	}
	d.Roles["limited"] = schema.Role{
		Boards:  map[string]schema.Grant{"sales": {Allow: []string{"view", "events"}, Where: "record.amount < 1000"}},
		Records: map[string]schema.Columns{"lead": {View: []string{"name"}}},
	}
	if _, err = migration.Run(ctx, c, d, true); err != nil {
		t.Fatal(err)
	}
	key, err := a.Login(ctx, flow.Login{External: "limited", Assign: []string{"limited"}})
	if err != nil {
		t.Fatal(err)
	}
	u := a.WithKey(key.Secret)
	root := lead(t, a, "", 0)
	for range 101 {
		lead(t, a, root, 2000)
	}
	first := lead(t, a, root, 20)
	second := lead(t, a, root, 30)
	links, err := u.Relations(ctx, root, flow.Links{Kind: "children", Limit: 1})
	if err != nil || len(links) != 1 || links[0].Source != first {
		t.Fatal(links, err)
	}
	filter := flow.Filter{Name: "relation.*", Record: root}
	events, err := u.Events(ctx, filter, 0, 1)
	if err != nil || len(events) != 1 || events[0].Relation != links[0].ID {
		t.Fatal(events, err)
	}
	if _, err = a.Archive(ctx, second, 1); err != nil {
		t.Fatal(err)
	}
	hidden, err := u.Events(ctx, filter, events[0].Cursor, 1)
	if err != nil || len(hidden) != 0 {
		t.Fatal(hidden, err)
	}
	if _, err = a.Restore(ctx, second, 2); err != nil {
		t.Fatal(err)
	}
	next, err := u.Events(ctx, filter, events[0].Cursor, 1)
	if err != nil || len(next) != 1 || next[0].Record != second {
		t.Fatal(next, err)
	}
}
