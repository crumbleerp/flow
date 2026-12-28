package engine_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/crumbleerp/flow"
	"github.com/crumbleerp/flow/schema"
)

func contract(t *testing.T, app *flow.App) flow.Record {
	t.Helper()
	rec, err := app.Records("contracts").Create(t.Context(), flow.Create{Fields: flow.Fields{"title": "A", "amount": 100}})
	if err != nil {
		t.Fatal(err)
	}
	return rec
}
func move(t *testing.T, a *flow.App, r flow.Record, board, stage string) flow.Record {
	t.Helper()
	next, err := a.Records(board).Move(t.Context(), r.ID, flow.Move{Version: r.Version, Stage: stage})
	if err != nil || next.Version != r.Version+1 || next.ID != r.ID {
		t.Fatal(board, stage, next, err)
	}
	return next
}
func TestNestedPortals(t *testing.T) {
	app, c := workflow(t, "contracts", nil)
	ctx := t.Context()
	r := move(t, app, contract(t, app), "contracts", "review")
	if len(r.Placements) != 4 {
		t.Fatal(r)
	}
	rows, err := app.Records("contracts").List(ctx, flow.List{})
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	review := rows[0].Placements[0].Review
	if review == nil || !review.Waiting || review.Wait != "all" || len(review.Branches) != 2 {
		t.Fatal(review)
	}
	blocked := func(board, to string) {
		t.Helper()
		if _, err := app.Records(board).Move(ctx, r.ID, flow.Move{Version: r.Version, Stage: to}); !errors.Is(err, flow.ErrWaiting) {
			t.Fatal(board, err)
		}
	}
	blocked("contracts", "decision")
	blocked("legal", "signed")
	r = move(t, app, r, "security", "cleared")
	r = move(t, app, r, "legal", "refused")
	blocked("contracts", "decision")
	r = move(t, app, r, "finance", "verified")
	if len(r.Placements) != 1 || r.Placements[0].Stage != "review" || r.Fields["reviews"] != json.Number("1") {
		t.Fatal(r)
	}
	status := r.Placements[0].Review
	if status == nil || status.ID != review.ID || !status.Completed || status.Waiting || status.Branches["legal"].Outcome != "refused" {
		t.Fatal(status)
	}
	again := func() {
		r = move(t, app, r, "contracts", "decision")
		r = move(t, app, r, "contracts", "draft")
		r = move(t, app, r, "contracts", "review")
	}
	again()
	if len(r.Placements) != 3 || !r.Placements[0].Review.Branches["finance"].Reused {
		t.Fatalf("expected finance reuse: %v", r)
	}
	r = move(t, app, r, "security", "cleared")
	r = move(t, app, r, "legal", "signed")
	if r.Fields["reviews"] != json.Number("2") {
		t.Fatal(r)
	}
	r, err = app.Edit(ctx, r.ID, flow.Edit{Version: r.Version, Fields: flow.Fields{"amount": 101}})
	if err != nil {
		t.Fatal(err)
	}
	again()
	if len(r.Placements) != 4 {
		t.Fatal("amount change did not invalidate finance", r)
	}
	var count int
	if err = c.QueryRow(ctx, "SELECT count(*) FROM flow.outbox WHERE event='contract.reviewed'").Scan(&count); err != nil || count != 2 {
		t.Fatal(count, err)
	}
}
func TestWait(t *testing.T) {
	for _, wait := range []string{"none", "any"} {
		t.Run(wait, func(t *testing.T) {
			app, _ := workflow(t, "contracts", func(d schema.Definition) { d.Boards["contracts"].Stages[1].Portals.Wait = wait })
			r := move(t, app, contract(t, app), "contracts", "review")
			if wait == "none" {
				r = move(t, app, r, "contracts", "decision")
			}
			r = move(t, app, r, "finance", "verified")
			if wait == "any" {
				r = move(t, app, r, "contracts", "decision")
			}
			r = move(t, app, r, "security", "cleared")
			r = move(t, app, r, "legal", "signed")
			want := json.Number("1")
			if wait == "none" {
				want = "0"
			}
			if r.Fields["reviews"] != want {
				t.Fatal(r)
			}
		})
	}
}
func TestPortalRollback(t *testing.T) {
	app, c := workflow(t, "contracts", func(d schema.Definition) { d.Boards["security"].Stages[0].Guard = "record.amount > 1000" })
	ctx := t.Context()
	r := contract(t, app)
	_, err := app.Records("contracts").Move(ctx, r.ID, flow.Move{Version: r.Version, Stage: "review"})
	if !errors.Is(err, flow.ErrGuard) {
		t.Fatal(err)
	}
	got, err := app.Get(ctx, r.ID)
	if err != nil || !reflect.DeepEqual(got, r) {
		t.Fatal(got, err)
	}
	var ok bool
	if err = c.QueryRow(ctx, "SELECT NOT EXISTS(SELECT FROM flow.visits) AND NOT EXISTS(SELECT FROM flow.outbox WHERE event='portal.opened')").Scan(&ok); err != nil || !ok {
		t.Fatal("partial portal commit", err)
	}
}

func TestAutomaticReview(t *testing.T) {
	app, c := workflow(t, "contracts", func(d schema.Definition) {
		d.Boards["contracts"].Stages[0].When.Enter.Move = "review"
		d.Boards["contracts"].Stages[1].Portals.When.Completed.Move = "decision"
		d.Boards["legal"].Stages[0].Portals.When.Completed.Move = "signed"
		d.Boards["security"].Stages[0].When.Enter.Move = "cleared"
	})
	r := contract(t, app)
	if r.Version != 1 || len(r.Placements) != 2 || r.Placements[0].Review.Branches["legal"].Outcome != "signed" {
		t.Fatal(r)
	}
	r = move(t, app, r, "finance", "verified")
	if len(r.Placements) != 1 || r.Placements[0].Stage != "decision" || r.Fields["reviews"] != json.Number("1") {
		t.Fatal(r)
	}
	var count int
	if err := c.QueryRow(t.Context(), "SELECT count(*) FROM flow.history").Scan(&count); err != nil || count != 2 {
		t.Fatal(count, err)
	}
}

func TestAutomaticGuardRollback(t *testing.T) {
	app, _ := workflow(t, "contracts", func(d schema.Definition) {
		d.Boards["contracts"].Stages[1].Portals.When.Completed.Move = "decision"
		d.Boards["contracts"].Stages[2].Guard = "record.amount > 500"
	})
	r := move(t, app, contract(t, app), "contracts", "review")
	r = move(t, app, r, "security", "cleared")
	r = move(t, app, r, "legal", "signed")
	_, err := app.Records("finance").Move(t.Context(), r.ID, flow.Move{Stage: "verified", Version: r.Version})
	if !errors.Is(err, flow.ErrGuard) {
		t.Fatal(err)
	}
	got, err := app.Get(t.Context(), r.ID)
	if err != nil || !reflect.DeepEqual(got, r) {
		t.Fatal(got, err)
	}
}
