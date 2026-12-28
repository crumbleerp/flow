package engine_test

import (
	"errors"
	"testing"

	"github.com/crumbleerp/flow"
	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/internal/migration"
	"github.com/crumbleerp/flow/schema"
)

func TestCompleteOnlyVisiblePlacement(t *testing.T) {
	app, c := workflow(t, "contracts", nil)
	ctx := t.Context()
	d, err := config.Load("../../examples/workflow/contracts.yaml")
	if err != nil {
		t.Fatal(err)
	}
	d.Roles = map[string]schema.Role{
		"operator": {
			Boards:  map[string]schema.Grant{"security": {Allow: []string{"move", "view"}}},
			Records: map[string]schema.Columns{"contract": {View: []string{"title"}}},
		},
	}
	if _, err = migration.Run(ctx, c, d, true); err != nil {
		t.Fatal(err)
	}
	session, err := app.Login(ctx, flow.Login{External: "op", Assign: []string{"operator"}})
	if err != nil {
		t.Fatal(err)
	}
	actor := app.WithKey(session.Secret)
	rec := move(t, app, contract(t, app), "contracts", "review")
	before, err := actor.Get(ctx, rec.ID)
	if err != nil || len(before.Placements) != 1 {
		t.Fatal(before, err)
	}
	result := move(t, actor, before, "security", "cleared")
	if len(result.Placements) != 1 || result.Placements[0].ID != before.Placements[0].ID || result.Placements[0].Stage != "cleared" || len(result.Fields) != 1 || result.Fields["title"] != "A" {
		t.Fatal(result)
	}
	if _, err = actor.Get(ctx, rec.ID); !errors.Is(err, flow.ErrMissing) {
		t.Fatal(err)
	}
	move(t, app, result, "legal", "signed")
}
