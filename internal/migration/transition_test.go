package migration

import (
	"strings"
	"testing"

	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/internal/testdb"
	"github.com/crumbleerp/flow/schema"
	"github.com/jackc/pgx/v5"
)

func assertDB(t *testing.T, c *pgx.Conn, sql string) {
	t.Helper()
	var ok bool
	if err := c.QueryRow(t.Context(), sql).Scan(&ok); err != nil || !ok {
		t.Fatalf("%s: %v", sql, err)
	}
}

func TestTransition(t *testing.T) {
	ctx := t.Context()
	c := testdb.New(t)()
	defer c.Close(ctx)
	d, err := config.Load("../../examples/sales/flow.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Run(ctx, c, d, true); err != nil {
		t.Fatal(err)
	}
	_, err = c.Exec(ctx, `WITH r AS (INSERT INTO flow.records(schema,archived,deleted)
 SELECT 'lead',CASE WHEN n=2 THEN now() END,CASE WHEN n=3 THEN now() END FROM generate_series(1,3) n RETURNING id),
 numbered AS (SELECT id,row_number() OVER (ORDER BY id) n FROM r),
 leads AS (INSERT INTO data.lead(id,name,email,verified) SELECT id,'A',n||'@flow.test',CASE WHEN n=1 THEN true END FROM numbered)
 INSERT INTO flow.placements(record,board,stage,position,local) SELECT id,'sales','processing',n,jsonb_build_object('n',n) FROM numbered`)
	if err != nil {
		t.Fatal(err)
	}
	s := d.Schemas["lead"]
	s.Fields["contact"] = s.Fields["email"]
	delete(s.Fields, "email")
	s.Indexes[1].Fields[0] = "contact"
	s.Fields["source"] = schema.Field{Type: "string", Required: true}
	s.Fields["verified"] = schema.Field{Type: "boolean", Default: false, Required: true}
	b := d.Boards["sales"]
	b.Stages[0].To = []string{"reviewing"}
	b.Stages[1].ID = "reviewing"
	for _, i := range []int{2, 3} {
		b.Stages[i].From = []string{"reviewing"}
	}
	m := config.Migration{From: 1, Migrations: []config.Step{
		{Rename: &config.Rename{Field: "lead.email", To: "contact"}},
		{Move: &config.Move{Board: "sales", From: "processing", To: "reviewing"}},
		{Fill: &config.Fill{Field: "lead.source", Value: "web's"}},
		{Fill: &config.Fill{Field: "lead.verified", Value: false}},
	}}
	run := func(apply bool) ([]string, error) { return RunWith(ctx, c, d, apply, &m) }
	if _, err := Run(ctx, c, d, true); err == nil {
		t.Fatal("implicit transformation")
	}
	m.From = 2
	if _, err := run(false); err == nil {
		t.Fatal("wrong revision")
	}
	m.From = 1
	m.Migrations[3].Fill.Value = "false"
	if _, err := run(true); err == nil {
		t.Fatal("invalid boolean")
	}
	m.Migrations[3].Fill.Value = false
	plan, err := run(false)
	if err != nil || len(plan) != 5 || strings.Contains(strings.Join(plan, " "), "web's") {
		t.Fatal(plan, err)
	}
	original := func() {
		assertDB(t, c, "SELECT count(*)=3 FROM data.lead WHERE email IS NOT NULL")
		assertDB(t, c, "SELECT count(*)=3 FROM flow.placements WHERE stage='processing'")
		assertDB(t, c, "SELECT count(*)=1 FROM flow.revisions")
		assertDB(t, c, "SELECT cursor=0 FROM flow.stream")
	}
	original()
	s.Indexes = append(s.Indexes, schema.Index{Fields: []string{"source"}, Unique: true})
	d.Schemas["lead"] = s
	if _, err := run(true); err == nil || !strings.Contains(err.Error(), "23505") {
		t.Fatal("expected rollback at unique index", err)
	}
	original()
	s.Indexes = s.Indexes[:2]
	d.Schemas["lead"] = s
	if _, err := run(true); err != nil {
		t.Fatal(err)
	}
	if p, err := run(true); err != nil || len(p) != 0 {
		t.Fatal(p, err)
	}
	assertDB(t, c, "SELECT count(*)=3 AND count(*) FILTER(WHERE verified)=1 FROM data.lead WHERE source='web''s' AND contact IS NOT NULL AND verified IS NOT NULL")
	assertDB(t, c, "SELECT count(*)=3 FROM flow.placements WHERE stage='reviewing' AND position=(local->>'n')::int")
	assertDB(t, c, "SELECT count(*)=3 FROM flow.records WHERE version=2")
	assertDB(t, c, "SELECT count(*)=3 FROM flow.history h JOIN flow.outbox o ON o.operation=h.id WHERE h.version=2 AND o.event='record.migrated' AND o.payload->>'to'='2'")
	assertDB(t, c, "SELECT cursor=3 FROM flow.stream")
	assertDB(t, c, "SELECT count(*)=2 FROM flow.revisions")
}

func TestMergeStageAndBackfill(t *testing.T) {
	ctx := t.Context()
	c := testdb.New(t)()
	defer c.Close(ctx)
	d, err := config.Load("../../examples/sales/flow.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Run(ctx, c, d, true); err != nil {
		t.Fatal(err)
	}
	_, err = c.Exec(ctx, `WITH r AS (INSERT INTO flow.records(schema) SELECT 'lead' FROM generate_series(1,3) RETURNING id),
 numbered AS (SELECT id,row_number() OVER (ORDER BY id) n FROM r),
 leads AS (INSERT INTO data.lead(id,name,amount) SELECT id,'A',CASE WHEN n=1 THEN 5 END FROM numbered)
 INSERT INTO flow.placements(record,board,stage,position,local)
 SELECT id,'sales',CASE WHEN n=1 THEN 'accepted' ELSE 'processing' END,CASE WHEN n=1 THEN 1 ELSE n-1 END,jsonb_build_object('n',n) FROM numbered`)
	if err != nil {
		t.Fatal(err)
	}
	m := config.Migration{From: 1, Migrations: []config.Step{{Fill: &config.Fill{Field: "lead.amount", Value: 0}}}}
	run := func() ([]string, error) { return RunWith(ctx, c, d, true, &m) }
	if _, err := run(); err != nil {
		t.Fatal(err)
	}
	if p, err := run(); err != nil || len(p) > 0 {
		t.Fatal(p, err)
	}
	assertDB(t, c, "SELECT sum(amount)=5 AND count(amount)=3 FROM data.lead")
	assertDB(t, c, "SELECT count(*)=2 FROM flow.history")
	m.Migrations[0].Fill.Value = 4
	if _, err := run(); err == nil {
		t.Fatal("accepted stale transition with different literal")
	}
	b := d.Boards["sales"]
	b.Stages = append(b.Stages[:1], b.Stages[2:]...)
	b.Stages[0].To = []string{"accepted", "rejected"}
	b.Stages[1].From = []string{"queue"}
	b.Stages[2].From = []string{"queue"}
	d.Boards["sales"] = b
	m = config.Migration{From: 2, Migrations: []config.Step{{Move: &config.Move{Board: "sales", From: "processing", To: "accepted"}}}}
	if _, err := run(); err != nil {
		t.Fatal(err)
	}
	assertDB(t, c, "SELECT count(*)=3 FROM flow.placements WHERE stage='accepted' AND position=(local->>'n')::int")
}
