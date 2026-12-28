package flow_test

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
	d, err := config.Load("examples/sales/flow.yaml")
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
