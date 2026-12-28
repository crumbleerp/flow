package engine_test

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/crumbleerp/flow"
	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/internal/migration"
	"github.com/crumbleerp/flow/internal/testdb"
	"github.com/crumbleerp/flow/schema"
	"github.com/jackc/pgx/v5"
)

func workflow(t *testing.T, file string, modify func(schema.Definition)) (*flow.App, *pgx.Conn) {
	t.Helper()
	c := testdb.New(t)()
	t.Cleanup(func() { c.Close(context.Background()) })
	d, err := config.Load("../../examples/workflow/" + file + ".yaml")
	if err != nil {
		t.Fatal(err)
	}
	if modify != nil {
		modify(d)
	}
	if _, err = migration.Run(t.Context(), c, d, true); err != nil {
		t.Fatal(err)
	}
	app, err := flow.Open(t.Context(), testdb.URL(c))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	return app, c
}
func TestEffects(t *testing.T) {
	app, c := workflow(t, "actions", nil)
	tasks := app.Records("tasks")
	ctx := t.Context()
	r, err := tasks.Create(ctx, flow.Create{})
	if err != nil || r.Fields["owner"] == nil {
		t.Fatal(r, err)
	}
	moved, err := tasks.Move(ctx, r.ID, flow.Move{Version: 1, Stage: "processing"})
	f := moved.Fields
	if err != nil || f["attempts"] != json.Number("1") || f["source"] != "queue" || f["owner"] != nil || f["started"] == nil || !reflect.DeepEqual(f["tags"], []any{"reviewed"}) {
		t.Fatal(moved, err)
	}
	var count int
	if err = c.QueryRow(ctx, "SELECT count(*) FROM flow.outbox WHERE event='task.started'").Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}
func TestEffectRollback(t *testing.T) {
	app, c := workflow(t, "actions", func(d schema.Definition) { d.Boards["tasks"].Stages[1].When.Enter.Increment["record.attempts"] = -1 })
	ctx := t.Context()
	tasks := app.Records("tasks")
	r, err := tasks.Create(ctx, flow.Create{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tasks.Move(ctx, r.ID, flow.Move{Version: 1, Stage: "processing"}); err == nil {
		t.Fatal("negative result accepted")
	}
	same, err := app.Get(ctx, r.ID)
	if err != nil || !reflect.DeepEqual(r, same) {
		t.Fatal(same, err)
	}
	var count int
	if err = c.QueryRow(ctx, "SELECT count(*) FROM flow.history").Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}
