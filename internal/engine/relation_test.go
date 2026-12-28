package engine_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/crumbleerp/flow"
	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/internal/migration"
	"github.com/crumbleerp/flow/schema"
)

func lead(t *testing.T, a *flow.App, parent flow.ID, amount int) flow.ID {
	t.Helper()
	r, err := a.Records("sales").Create(t.Context(), flow.Create{Parent: parent, Fields: flow.Fields{"name": "task", "amount": amount}})
	if err != nil {
		t.Fatal(err)
	}
	return r.ID
}

func TestRelations(t *testing.T) {
	a, _ := setup(t)
	ctx := t.Context()
	root := lead(t, a, "", 0)
	child := lead(t, a, root, 0)
	leaf := lead(t, a, child, 0)
	q := a.Records("sales").Query().Linked(root, "children")
	children, err := q.Where("record.amount >= 0").Limit(1).Get(ctx)
	if err != nil || len(children) != 1 || children[0].ID != child {
		t.Fatal(children, err)
	}
	if parents, err := q.Linked(leaf, "parent").Get(ctx); err != nil || len(parents) != 1 || parents[0].ID != child {
		t.Fatal(parents, err)
	}
	if root == child {
		t.Fatal("subtask shares record")
	}
	for _, tc := range []struct {
		from, to flow.ID
		kind     string
		want     error
	}{
		{root, root, "related", flow.ErrRelation}, {root, leaf, "parent", flow.ErrCycle}, {leaf, root, "children", flow.ErrCycle},
		{leaf, root, "parent", flow.ErrCardinality}, {leaf, root, "invalid", flow.ErrRelation},
	} {
		if _, err := a.Link(ctx, tc.from, tc.kind, tc.to); !errors.Is(err, tc.want) {
			t.Fatal(tc, err)
		}
	}
	links, err := a.Relations(ctx, root, flow.Links{Kind: "children"})
	if err != nil || len(links) != 1 || links[0].Source != child || links[0].Target != root {
		t.Fatal(links, err)
	}
	if _, err = a.Unlink(ctx, links[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Unlink(ctx, links[0].ID); !errors.Is(err, flow.ErrMissing) {
		t.Fatal(err)
	}
	rel, err := a.Link(ctx, root, "children", child)
	if err != nil || rel.Source != child || rel.ID == links[0].ID {
		t.Fatal(rel, err)
	}
	if _, err = a.Link(ctx, child, "related", root); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Link(ctx, flow.ID(strings.ToUpper(string(root))), "related", child); !errors.Is(err, flow.ErrConflict) {
		t.Fatal(err)
	}
	page, err := a.Relations(ctx, root, flow.Links{Limit: 1})
	if err != nil || len(page) != 1 {
		t.Fatal(page, err)
	}
	more, err := a.Relations(ctx, root, flow.Links{After: page[0].ID})
	if err != nil || len(more) != 1 || page[0].ID == more[0].ID {
		t.Fatal(more, err)
	}
	if _, err = a.Archive(ctx, child, 1); err != nil {
		t.Fatal(err)
	}
	if l, err := a.Relations(ctx, root, flow.Links{}); err != nil || len(l) != 0 {
		t.Fatal(l, err)
	}
	if _, err = a.Link(ctx, root, "parent", leaf); !errors.Is(err, flow.ErrCycle) {
		t.Fatal(err)
	}
	if _, err = a.Restore(ctx, child, 2); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Delete(ctx, child, 3); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Link(ctx, leaf, "parent", root); err != nil {
		t.Fatal(err)
	}
	events, err := a.Events(ctx, flow.Filter{Name: "relation.deleted", Record: root}, 0, 10)
	if err != nil || len(events) != 3 || events[0].Relation != links[0].ID {
		t.Fatal(events, err)
	}
}

func TestConcurrentCycle(t *testing.T) {
	a, _ := setup(t)
	ctx := t.Context()
	x, y, z, w := lead(t, a, "", 0), lead(t, a, "", 0), lead(t, a, "", 0), lead(t, a, "", 0)
	if _, err := a.Link(ctx, x, "blocks", y); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Link(ctx, z, "blocks", w); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	result := make(chan error, 2)
	for _, pair := range [][2]flow.ID{{y, z}, {w, x}} {
		go func() { <-start; _, err := a.Link(ctx, pair[0], "blocks", pair[1]); result <- err }()
	}
	close(start)
	first, second := <-result, <-result
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, flow.ErrCycle) {
		t.Fatal(first, second)
	}
}

func TestRelationPermissions(t *testing.T) {
	a, c := setup(t)
	ctx := t.Context()
	d, err := config.Load("../../examples/sales/relations.yaml")
	if err != nil {
		t.Fatal(err)
	}
	d.Relations["peer"] = schema.Relation{Symmetric: true, Cardinality: "one"}
	if _, err = migration.Run(ctx, c, d, true); err != nil {
		t.Fatal(err)
	}
	key, err := a.Login(ctx, flow.Login{External: "user", Assign: []string{"coordinator", "reader"}})
	if err != nil {
		t.Fatal(err)
	}
	u := a.WithKey(key.Secret)
	x, y, z := lead(t, a, "", 0), lead(t, a, "", 2000), lead(t, a, "", 10)
	if _, err = u.Link(ctx, x, "parent", y); !errors.Is(err, flow.ErrDenied) {
		t.Fatal(err)
	}
	if _, err = u.Records("sales").Create(ctx, flow.Create{Parent: y, Fields: flow.Fields{"name": "orphan"}}); !errors.Is(err, flow.ErrDenied) {
		t.Fatal(err)
	}
	if page, err := a.Records("sales").List(ctx, flow.List{}); err != nil || len(page) != 3 {
		t.Fatal(page, err)
	}
	if _, err = u.Link(ctx, x, "peer", z); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Link(ctx, y, "peer", z); !errors.Is(err, flow.ErrCardinality) {
		t.Fatal(err)
	}
	if _, err = a.Link(ctx, x, "duplicate", y); err != nil {
		t.Fatal(err)
	}
	if ev, err := u.Events(ctx, flow.Filter{Name: "relation.*"}, 0, 10); err != nil || len(ev) != 1 || ev[0].Payload["kind"] != "peer" {
		t.Fatal(ev, err)
	}
	if err = a.Grant(ctx, key.Key.Subject, []string{"reader"}); err != nil {
		t.Fatal(err)
	}
	if _, err = u.Link(ctx, x, "related", z); !errors.Is(err, flow.ErrDenied) {
		t.Fatal(err)
	}
}

func TestHiddenNeighbors(t *testing.T) {
	a, c := setup(t)
	ctx := t.Context()
	d, err := config.Load("../../examples/sales/relations.yaml")
	if err != nil {
		t.Fatal(err)
	}
	d.Roles["limited"] = schema.Role{
		Boards:  map[string]schema.Grant{"sales": {Allow: []string{"view", "events", "link"}, Where: "record.amount < 1000"}},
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
	root := lead(t, a, "", 10)
	hidden := lead(t, a, root, 2000)
	visible := lead(t, a, root, 15)
	links, err := u.Relations(ctx, root, flow.Links{Kind: "children", Limit: 1})
	if err != nil || len(links) != 1 || links[0].Source != visible {
		t.Fatal(links, err)
	}
	rows, err := u.Records("sales").Query().Linked(root, "children").Limit(1).Get(ctx)
	if err != nil || len(rows) != 1 || rows[0].ID != visible || len(rows[0].Fields) != 1 || rows[0].Fields["name"] != "task" {
		t.Fatal(rows, err)
	}
	events, err := u.Events(ctx, flow.Filter{Name: "relation.*", Record: root}, 0, 10)
	if err != nil || len(events) != 1 || events[0].Relation != links[0].ID {
		t.Fatal(events, err)
	}
	if _, err = u.Relations(ctx, hidden, flow.Links{}); !errors.Is(err, flow.ErrMissing) {
		t.Fatal(err)
	}
	private, err := a.Relations(ctx, hidden, flow.Links{})
	if err != nil || len(private) != 1 {
		t.Fatal(private, err)
	}
	if _, err = u.Unlink(ctx, private[0].ID); !errors.Is(err, flow.ErrMissing) {
		t.Fatal(err)
	}
}
