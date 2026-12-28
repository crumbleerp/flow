package engine_test

import (
	"context"
	"testing"

	"github.com/crumbleerp/flow"
)

func TestReplay(t *testing.T) {
	app, _ := workflow(t, "actions", nil)
	ctx := t.Context()
	tasks := app.Records("tasks")
	r, err := tasks.Create(ctx, flow.Create{})
	if err != nil {
		t.Fatal(err)
	}
	move(t, app, r, "tasks", "processing")
	page, err := app.Events(ctx, flow.Filter{Name: "*"}, 0, 3)
	if err != nil || len(page) != 3 || page[0].Name != "record.created" {
		t.Fatal(page, err)
	}
	for i, e := range page {
		if e.Cursor != flow.Cursor(i+1) || e.Ordinal != i+1 || e.Operation != page[0].Operation || e.Record != r.ID || e.Version != 1 || e.Payload["id"] != string(r.ID) || e.ID == "" || e.Created.IsZero() {
			t.Fatal(e)
		}
	}
	rest, err := app.Events(ctx, flow.Filter{Name: "stage.*", Record: r.ID, Board: "tasks"}, page[2].Cursor, 0)
	if err != nil || len(rest) != 2 || rest[0].Stage != "queue" || rest[1].Stage != "processing" || rest[0].Cursor >= rest[1].Cursor {
		t.Fatal(rest, err)
	}
	domain, err := app.Events(ctx, flow.Filter{Name: "task.started", Stage: "processing", Placement: r.Placements[0].ID}, 0, 0)
	if err != nil || len(domain) != 1 || domain[0].Operation != rest[0].Operation {
		t.Fatal(domain, err)
	}
	if _, err = app.Events(ctx, flow.Filter{Name: "stage*"}, 0, 0); err == nil {
		t.Fatal("bad pattern accepted")
	}
}

func TestPortalEvents(t *testing.T) {
	app, _ := workflow(t, "contracts", nil)
	ctx := t.Context()
	r := move(t, app, contract(t, app), "contracts", "review")
	visit := r.Placements[0].Review.ID
	events, err := app.Events(ctx, flow.Filter{Name: "portal.opened", Visit: visit}, 0, 100)
	if err != nil || len(events) != 2 || events[0].Board != "finance" || events[1].Board != "legal" {
		t.Fatal(events, err)
	}
	r = move(t, app, r, "security", "cleared")
	r = move(t, app, r, "legal", "refused")
	move(t, app, r, "finance", "verified")
	events, err = app.Events(ctx, flow.Filter{Name: "contract.reviewed", Board: "contracts", Visit: visit}, 0, 100)
	if err != nil || len(events) != 1 || events[0].Stage != "review" {
		t.Fatal(events, err)
	}
}

func TestEventCommitOrder(t *testing.T) {
	app, c := setup(t)
	ctx := t.Context()
	tx, err := c.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	// Hold the first range uncommitted while a second writer queues.
	if _, err = tx.Exec(ctx, `WITH r AS (INSERT INTO flow.records(schema) VALUES('lead') RETURNING id),
 h AS (INSERT INTO flow.history(record,version,actor,changes) SELECT id,1,'test','{}' FROM r RETURNING id),
 b AS (UPDATE flow.stream SET cursor=cursor+1 RETURNING cursor)
 INSERT INTO flow.outbox(cursor,event,operation,ordinal,payload) SELECT cursor,'test.first',id,1,'{}' FROM b,h`); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := app.Records("sales").Create(ctx, flow.Create{Fields: flow.Fields{"name": "B"}})
		done <- err
	}()
	before, err := app.Events(ctx, flow.Filter{Name: "*"}, 0, 10)
	if err != nil || len(before) != 0 {
		t.Fatal(before, err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	all, err := app.Events(ctx, flow.Filter{Name: "*"}, 0, 10)
	if err != nil || len(all) != 4 || all[0].Name != "test.first" || all[1].Cursor != 2 {
		t.Fatal(all, err)
	}
}

func TestFieldEvents(t *testing.T) {
	app, _ := setup(t)
	ctx := t.Context()
	r, err := app.Records("sales").Create(ctx, flow.Create{Fields: flow.Fields{"name": "A", "email": "a@example.org"}})
	if err != nil {
		t.Fatal(err)
	}
	r, err = app.Edit(ctx, r.ID, flow.Edit{Version: r.Version, Fields: flow.Fields{"verified": false, "email": nil, "amount": 50}})
	if err != nil {
		t.Fatal(err)
	}
	move(t, app, r, "sales", "processing")
	all, err := app.Events(ctx, flow.Filter{Name: "field.*"}, 0, 100)
	if err != nil || len(all) != 3 || all[0].Payload["field"] != "amount" || all[1].Payload["before"] != "a@example.org" || all[1].Payload["after"] != nil {
		t.Fatal(all, err)
	}
	one, err := app.Events(ctx, flow.Filter{Name: "*", Field: "status", Record: r.ID}, 0, 100)
	if err != nil || len(one) != 1 || one[0].Payload["before"] != "pending" || one[0].Payload["after"] != "processing" {
		t.Fatal(one, err)
	}
}
