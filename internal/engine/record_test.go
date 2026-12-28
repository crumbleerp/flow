package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/crumbleerp/flow"
	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/internal/migration"
	"github.com/crumbleerp/flow/internal/testdb"
	"github.com/jackc/pgx/v5"
)

func setup(t *testing.T) (*flow.App, *pgx.Conn) {
	t.Helper()
	ctx := t.Context()
	c := testdb.New(t)()
	t.Cleanup(func() { c.Close(context.Background()) })
	d, err := config.Load("../../examples/sales/flow.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = migration.Run(ctx, c, d, true); err != nil {
		t.Fatal(err)
	}
	app, err := flow.Open(ctx, testdb.URL(c))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	return app, c
}

func TestCreate(t *testing.T) {
	app, c := setup(t)
	ctx := t.Context()
	sales := app.Records("sales")
	for _, input := range []flow.Create{
		{}, {Stage: "accepted", Fields: flow.Fields{"name": "invalid"}},
		{Fields: flow.Fields{"name": "invalid", "status": "won"}},
		{Fields: flow.Fields{"name": "invalid", "amount": -1}},
		{Fields: flow.Fields{"name": "invalid", "email": "bad"}},
	} {
		if _, err := sales.Create(ctx, input); err == nil {
			t.Fatalf("accepted %v", input)
		}
	}
	input := flow.Create{Fields: flow.Fields{"name": "Alex", "email": "a@example.com"}}
	r, err := sales.Create(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if r.Version != 1 || r.Fields["amount"] != json.Number("0") || r.Fields["verified"] != false || r.Fields["status"] != "pending" || len(r.Placements) != 1 || r.Placements[0].Stage != "queue" {
		t.Fatal(r)
	}
	got, err := app.Get(ctx, r.ID)
	if err != nil || !reflect.DeepEqual(got, r) {
		t.Fatal(got, err)
	}
	if _, err := sales.Create(ctx, input); !errors.Is(err, flow.ErrConflict) {
		t.Fatal(err)
	}
	for _, table := range []string{"flow.records", "data.lead", "flow.placements", "flow.history", "flow.outbox"} {
		var count int
		want := 1
		if table == "flow.outbox" {
			want = 3
		}
		if err = c.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil || count != want {
			t.Fatalf("%s: %d %v", table, count, err)
		}
	}
}

func TestMoves(t *testing.T) {
	app, c := setup(t)
	sales := app.Records("sales")
	ctx := t.Context()
	rec, err := sales.Create(ctx, flow.Create{Fields: flow.Fields{"name": "Alex"}})
	if err != nil {
		t.Fatal(err)
	}
	move := func(version int64, to string) (flow.Record, error) {
		return sales.Move(ctx, rec.ID, flow.Move{Version: version, Stage: to})
	}
	if _, err = move(1, "accepted"); !errors.Is(err, flow.ErrTransition) {
		t.Fatal(err)
	}
	working, err := move(1, "processing")
	if err != nil || working.Version != 2 || working.Fields["status"] != "processing" || working.Placements[0].ID != rec.Placements[0].ID {
		t.Fatal(working, err)
	}
	if _, err = move(2, "queue"); !errors.Is(err, flow.ErrTransition) {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for _, to := range []string{"accepted", "rejected"} {
		go func() { _, err := move(2, to); results <- err }()
	}
	a, b := <-results, <-results
	if !(a == nil && errors.Is(b, flow.ErrConflict) || b == nil && errors.Is(a, flow.ErrConflict)) {
		t.Fatal(a, b)
	}
	final, err := app.Get(ctx, rec.ID)
	if err != nil || final.Version != 3 || final.Fields["status"] != map[string]string{"accepted": "won", "rejected": "lost"}[final.Placements[0].Stage] {
		t.Fatal(final, err)
	}
	var n int
	if err = c.QueryRow(ctx, "SELECT count(*) FROM flow.history").Scan(&n); err != nil || n != 3 {
		t.Fatal(n, err)
	}
}

func TestOrder(t *testing.T) {
	app, c := setup(t)
	sales := app.Records("sales")
	ctx := t.Context()
	create := func(name string) flow.Record {
		r, err := sales.Create(ctx, flow.Create{Fields: flow.Fields{"name": name}})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	a, b, last := create("a"), create("b"), create("c")
	order := func(want string) {
		var got string
		if err := c.QueryRow(ctx, "SELECT string_agg(name,'' ORDER BY position) FROM flow.placements p JOIN data.lead l ON l.id=p.record WHERE stage='queue'").Scan(&got); err != nil || got != want {
			t.Fatal(got, err)
		}
	}
	move := func(pos flow.Position) {
		t.Helper()
		var err error
		last, err = sales.Move(ctx, last.ID, flow.Move{Version: last.Version, Position: pos})
		if err != nil {
			t.Fatal(err)
		}
	}
	move(flow.Position{Before: a.Placements[0].ID})
	order("cab")
	move(flow.Position{Edge: "first"})
	if last.Version != 2 {
		t.Fatal(last.Version)
	}
	move(flow.Position{After: a.Placements[0].ID})
	order("acb")
	move(flow.Position{Before: b.Placements[0].ID})
	if last.Version != 3 {
		t.Fatal(last.Version)
	}
	move(flow.Position{Edge: "last"})
	order("abc")
	for _, pos := range []flow.Position{{Before: last.Placements[0].ID}, {Edge: "middle"}, {Before: a.Placements[0].ID, Edge: "first"}} {
		if _, err := sales.Move(ctx, last.ID, flow.Move{Version: last.Version, Position: pos}); !errors.Is(err, flow.ErrPosition) {
			t.Fatal(err)
		}
	}
	if _, err := sales.Move(ctx, last.ID, flow.Move{Version: last.Version, Stage: "processing", Position: flow.Position{Before: a.Placements[0].ID}}); !errors.Is(err, flow.ErrPosition) {
		t.Fatal(err)
	}
	var n int
	if err := c.QueryRow(ctx, "SELECT count(*) FROM flow.outbox WHERE event='stage.entered'").Scan(&n); err != nil || n != 3 {
		t.Fatal(n, err)
	}
}

func TestConcurrentOrder(t *testing.T) {
	app, c := setup(t)
	ctx := t.Context()
	sales := app.Records("sales")
	cards := make([]flow.Record, 5)
	for i := range cards {
		var err error
		cards[i], err = sales.Create(ctx, flow.Create{Fields: flow.Fields{"name": "A"}})
		if err != nil {
			t.Fatal(err)
		}
	}
	out := make(chan error, len(cards))
	for _, r := range cards[2:] {
		go func() {
			_, err := sales.Move(ctx, r.ID, flow.Move{Version: 1, Position: flow.Position{Before: cards[1].Placements[0].ID}})
			out <- err
		}()
	}
	for range cards[2:] {
		if err := <-out; err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := c.QueryRow(ctx, "SELECT count(DISTINCT position) FROM flow.placements WHERE position>1 AND position<2").Scan(&n); err != nil || n != 3 {
		t.Fatal(n, err)
	}
}

func TestEdit(t *testing.T) {
	app, _ := setup(t)
	ctx := t.Context()
	r, err := app.Records("sales").Create(ctx, flow.Create{Fields: flow.Fields{"name": "Alex", "email": "alex@example.org", "verified": true, "amount": 55}})
	if err != nil {
		t.Fatal(err)
	}
	for _, fields := range []flow.Fields{{"name": nil}, {"status": "lost"}, {"unknown": nil}, {"amount": "3"}} {
		if _, err = app.Edit(ctx, r.ID, flow.Edit{Version: 1, Fields: fields}); err == nil {
			t.Fatal(fields)
		}
	}
	next, err := app.Edit(ctx, r.ID, flow.Edit{Version: 1, Fields: flow.Fields{"amount": 0, "verified": false, "email": nil}})
	if err != nil || next.Fields["name"] != "Alex" || next.Fields["verified"] != false || next.Fields["amount"] != json.Number("0") || next.Version != 2 {
		t.Fatal(next, err)
	}
	if _, ok := next.Fields["email"]; ok {
		t.Fatal("email retained")
	}
}

func TestLifecycle(t *testing.T) {
	app, c := setup(t)
	ctx := t.Context()
	sales := app.Records("sales")
	r, err := sales.Create(ctx, flow.Create{Fields: flow.Fields{"name": "A"}})
	if err != nil {
		t.Fatal(err)
	}
	other, err := sales.Create(ctx, flow.Create{Fields: flow.Fields{"name": "B"}})
	if err != nil {
		t.Fatal(err)
	}
	state, err := app.Archive(ctx, r.ID, 1)
	if err != nil || state.Version != 2 || state.Status != "archived" {
		t.Fatal(state, err)
	}
	if _, err = app.Get(ctx, r.ID); !errors.Is(err, flow.ErrMissing) {
		t.Fatal(err)
	}
	if rows, err := sales.List(ctx, flow.List{}); err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	if _, err = sales.Move(ctx, other.ID, flow.Move{Version: 1, Position: flow.Position{Before: r.Placements[0].ID}}); !errors.Is(err, flow.ErrPosition) {
		t.Fatal(err)
	}
	if _, err = app.Restore(ctx, r.ID, 1); !errors.Is(err, flow.ErrConflict) {
		t.Fatal(err)
	}
	if _, err = app.Restore(ctx, r.ID, 2); err != nil {
		t.Fatal(err)
	}
	restored, err := app.Get(ctx, r.ID)
	if err != nil || restored.Placements[0] != r.Placements[0] {
		t.Fatal(restored, err)
	}
	if _, err = app.Delete(ctx, r.ID, 3); err != nil {
		t.Fatal(err)
	}
	if _, err = app.Restore(ctx, r.ID, 4); !errors.Is(err, flow.ErrMissing) {
		t.Fatal(err)
	}
	if _, err = app.Get(ctx, r.ID); !errors.Is(err, flow.ErrMissing) {
		t.Fatal(err)
	}
	var kept bool
	if err = c.QueryRow(ctx, "SELECT completed IS NOT NULL FROM flow.placements p JOIN data.lead l ON l.id=p.record WHERE p.record=$1", r.ID).Scan(&kept); err != nil || !kept {
		t.Fatal(kept, err)
	}
}

func TestAttach(t *testing.T) {
	app, c := setup(t)
	ctx := t.Context()
	sales, review := app.Records("sales"), app.Records("review")
	r, err := sales.Create(ctx, flow.Create{Fields: flow.Fields{"name": "B"}})
	if err != nil {
		t.Fatal(err)
	}
	d, err := config.Load("../../examples/sales/parallel.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = migration.Run(ctx, c, d, true); err != nil {
		t.Fatal(err)
	}
	if _, err = review.Attach(ctx, r.ID, flow.Attach{Version: 1, Stage: "checked"}); !errors.Is(err, flow.ErrEntry) {
		t.Fatal(err)
	}
	joined, err := review.Attach(ctx, r.ID, flow.Attach{Version: 1, Stage: "incoming"})
	if err != nil || len(joined.Placements) != 2 {
		t.Fatal(joined, err)
	}
	if _, err = review.Attach(ctx, r.ID, flow.Attach{Version: 2, Stage: "incoming"}); !errors.Is(err, flow.ErrConflict) {
		t.Fatal(err)
	}
	if _, err = review.Move(ctx, r.ID, flow.Move{Version: 2, Stage: "checked"}); err != nil {
		t.Fatal(err)
	}
	rows, err := sales.List(ctx, flow.List{})
	if err != nil || len(rows) != 1 || rows[0].ID != r.ID || rows[0].Fields["verified"] != true || rows[0].Placements[0] != r.Placements[0] {
		t.Fatal(rows, err)
	}
}

func TestGuard(t *testing.T) {
	app, c := setup(t)
	ctx := t.Context()
	d, err := config.Load("../../examples/sales/guarded.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = migration.Run(ctx, c, d, true); err != nil {
		t.Fatal(err)
	}
	approve := app.Records("approval")
	in := flow.Create{Fields: flow.Fields{"name": "A"}}
	if _, err = approve.Create(ctx, in); !errors.Is(err, flow.ErrGuard) {
		t.Fatal(err)
	}
	r, err := app.Records("sales").Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = approve.Attach(ctx, r.ID, flow.Attach{Stage: "pending", Version: 1}); !errors.Is(err, flow.ErrGuard) {
		t.Fatal(err)
	}
	in.Fields["amount"] = 100
	r, err = approve.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = approve.Move(ctx, r.ID, flow.Move{Stage: "approved", Version: 1}); !errors.Is(err, flow.ErrGuard) {
		t.Fatal(err)
	}
	unchanged, err := app.Get(ctx, r.ID)
	if err != nil || !reflect.DeepEqual(r, unchanged) {
		t.Fatal(unchanged, err)
	}
	if _, err = app.Edit(ctx, r.ID, flow.Edit{Version: 1, Fields: flow.Fields{"verified": true, "email": "a@example.org"}}); err != nil {
		t.Fatal(err)
	}
	approved, err := approve.Move(ctx, r.ID, flow.Move{Version: 2, Stage: "approved"})
	if err != nil || approved.Fields["status"] != "won" {
		t.Fatal(approved, err)
	}
	d.Boards["approval"].Stages[0].Guard = "record.typo"
	if d.Validate() == nil {
		t.Fatal("invalid guard accepted")
	}
}
