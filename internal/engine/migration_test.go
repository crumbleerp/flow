package engine_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/internal/migration"
	"github.com/crumbleerp/flow/schema"
)

func TestMigrateNestedPortal(t *testing.T) {
	ctx := t.Context()
	app, c := workflow(t, "contracts", nil)
	r := move(t, app, contract(t, app), "contracts", "review")
	d, err := config.Load("../../examples/workflow/contracts.yaml")
	if err != nil {
		t.Fatal(err)
	}
	parent := d.Boards["contracts"].Stages
	parent[0].To = []string{"reviewing"}
	parent[1].ID = "reviewing"
	parent[1].Portals.Open["legal"] = schema.Portal{Stage: "pending"}
	child := d.Boards["legal"].Stages
	child[0].ID = "pending"
	m := config.Migration{From: 1, Migrations: []config.Step{
		{Move: &config.Move{Board: "contracts", From: "review", To: "reviewing"}},
		{Move: &config.Move{Board: "legal", From: "incoming", To: "pending"}},
	}}
	run := func(apply bool) error { _, err := migration.RunWith(ctx, c, d, apply, &m); return err }
	parent[1].Portals.Wait = "any"
	if err := run(false); err == nil {
		t.Fatal("changed wait on an active portal")
	}
	parent[1].Portals.Wait = "all"
	if err := run(true); err != nil {
		t.Fatal(err)
	}
	current, err := app.Get(ctx, r.ID)
	if err != nil || current.Version != r.Version+1 || len(current.Placements) != 4 {
		t.Fatal(current, err)
	}
	current = move(t, app, current, "security", "cleared")
	current = move(t, app, current, "legal", "signed")
	current = move(t, app, current, "finance", "verified")
	if len(current.Placements) != 1 || current.Placements[0].Stage != "reviewing" || current.Fields["reviews"] != json.Number("1") {
		t.Fatal(current)
	}
	move(t, app, current, "contracts", "decision")
}

func TestPendingPortalRoute(t *testing.T) {
	var d schema.Definition
	app, c := workflow(t, "contracts", func(def schema.Definition) {
		sec := def.Boards["security"]
		sec.Stages[0].To = []string{"cleared", "extra"}
		sec.Stages = append(sec.Stages, schema.Stage{ID: "extra", To: []string{"cleared"}})
		def.Boards["security"] = sec
		d = def
	})
	r := move(t, app, contract(t, app), "contracts", "review")
	move(t, app, r, "security", "extra")
	sec := d.Boards["security"].Stages
	sec[0].To = []string{"cleared", "additional"}
	sec[2].ID = "additional"
	sec[2].To = nil
	m := config.Migration{From: 1, Migrations: []config.Step{{Move: &config.Move{Board: "security", From: "extra", To: "additional"}}}}
	for _, apply := range []bool{false, true} {
		_, err := migration.RunWith(t.Context(), c, d, apply, &m)
		if err == nil || !strings.Contains(err.Error(), "unfinished portal") {
			t.Fatal(err)
		}
	}
}
