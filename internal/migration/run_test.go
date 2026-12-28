package migration

import (
	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/internal/testdb"
	"github.com/crumbleerp/flow/schema"
	"github.com/jackc/pgx/v5"
	"sync"
	"testing"
)

func TestPostgres(t *testing.T) {
	ctx := t.Context()
	connect := testdb.New(t)
	c := connect()
	defer c.Close(ctx)
	d, err := config.Load("../../examples/sales/flow.yaml")
	if err != nil {
		t.Fatal(err)
	}
	run := func(apply bool) []string {
		p, err := Run(ctx, c, d, apply)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	check := func(sql string) {
		var ok bool
		if err := c.QueryRow(ctx, sql).Scan(&ok); err != nil || !ok {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	if len(run(false)) == 0 {
		t.Fatal("empty plan")
	}
	check("SELECT to_regnamespace('flow') IS NULL")
	other := connect()
	third := connect()
	defer third.Close(ctx)
	defer other.Close(ctx)
	var group sync.WaitGroup
	ready := make(chan struct{})
	for _, conn := range []*pgx.Conn{c, other, third} {
		group.Go(func() {
			<-ready
			if _, err := Run(ctx, conn, d, true); err != nil {
				t.Error(err)
			}
		})
	}
	close(ready)
	group.Wait()
	if len(run(true)) != 0 {
		t.Fatal("expected no changes")
	}
	check("SELECT count(*)=1 FROM flow.revisions")
	if _, err = c.Exec(ctx, "WITH r AS (INSERT INTO flow.records(schema) VALUES ('lead'),('lead') RETURNING id) INSERT INTO data.lead(id,name) SELECT id,'A' FROM r"); err != nil {
		t.Fatal(err)
	}
	check("SELECT bool_and(uuid_extract_version(id)=7) FROM data.lead")
	if _, err = c.Exec(ctx, "WITH r AS (INSERT INTO flow.records(schema) VALUES ('other') RETURNING id) INSERT INTO data.lead(id,name) SELECT id,'B' FROM r"); err == nil {
		t.Fatal("discriminator mismatch allowed")
	}
	s := d.Schemas["lead"]
	s.Fields["notes"] = schema.Field{Type: "string"}
	s.Indexes = append(s.Indexes, schema.Index{Fields: []string{"name"}, Unique: true})
	d.Schemas["lead"] = s
	if _, err = Run(ctx, c, d, true); err == nil {
		t.Fatal("expected unique conflict")
	}
	check("SELECT count(*)=1 FROM flow.revisions")
	check("SELECT NOT EXISTS(SELECT FROM information_schema.columns WHERE table_schema='data' AND table_name='lead' AND column_name='notes')")
	s.Indexes = s.Indexes[:2]
	d.Schemas["lead"] = s
	run(true)
	check("SELECT count(*)=2 FROM data.lead WHERE notes IS NULL")
	delete(s.Fields, "notes")
	if _, err = Run(ctx, c, d, true); err == nil {
		t.Fatal("unsafe drop allowed")
	}
	check("SELECT count(*)=2 FROM flow.revisions")
}

func TestUpgrade(t *testing.T) {
	ctx := t.Context()
	c := testdb.New(t)()
	defer c.Close(ctx)
	d, err := config.Load("../../examples/sales/flow.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Exec(ctx, core); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Exec(ctx, "INSERT INTO flow.revisions(definition) VALUES($1)", d); err != nil {
		t.Fatal(err)
	}
	for _, apply := range []bool{false, true} {
		plan, err := Run(ctx, c, d, apply)
		if err != nil || len(plan) != Version-1 {
			t.Fatalf("upgrade %v: %v %v", apply, plan, err)
		}
	}
	var ok bool
	if err = c.QueryRow(ctx, "SELECT (SELECT count(*) FROM flow.revisions)=1 AND (SELECT max(version) FROM flow.migrations)=$1", Version).Scan(&ok); err != nil || !ok {
		t.Fatal("unexpected revision after upgrade", err)
	}
}

func TestUpgradePlacements(t *testing.T) {
	ctx := t.Context()
	c := testdb.New(t)()
	defer c.Close(ctx)
	d, err := config.Load("../../examples/sales/flow.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Exec(ctx, core+placements); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Exec(ctx, "INSERT INTO flow.revisions(definition) VALUES($1)", d); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Exec(ctx, "WITH r AS (INSERT INTO flow.records(schema) VALUES ('lead') RETURNING id) INSERT INTO flow.placements(record,board,stage,position) SELECT id,'sales','queue',1 FROM r"); err != nil {
		t.Fatal(err)
	}
	plan, err := Run(ctx, c, d, true)
	if err != nil || len(plan) != Version-2 {
		t.Fatal(plan, err)
	}
	var ok bool
	if err = c.QueryRow(ctx, "SELECT (SELECT count(*) FROM flow.placements)=1 AND (SELECT count(*) FROM flow.visits)=0 AND (SELECT count(*) FROM flow.revisions)=1").Scan(&ok); err != nil || !ok {
		t.Fatal(err)
	}
}

func TestEventUpgrade(t *testing.T) {
	ctx := t.Context()
	c := testdb.New(t)()
	defer c.Close(ctx)
	d, err := config.Load("../../examples/sales/flow.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Exec(ctx, core+placements+portals); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Exec(ctx, "INSERT INTO flow.revisions(definition) VALUES($1)", d); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Exec(ctx, `WITH r AS (INSERT INTO flow.records(schema) VALUES ('lead') RETURNING id),
 h AS (INSERT INTO flow.history(record,version,actor,changes) SELECT id,1,'test','{}' FROM r RETURNING id)
 INSERT INTO flow.outbox(operation,ordinal,event,payload) SELECT id,n,'test.old','{}' FROM h,unnest(ARRAY[2,1]) n`); err != nil {
		t.Fatal(err)
	}
	if _, err = Run(ctx, c, d, true); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err = c.QueryRow(ctx, "SELECT bool_and(ordinal=cursor) AND (SELECT cursor FROM flow.stream)=2 FROM flow.outbox").Scan(&ok); err != nil || !ok {
		t.Fatal(ok, err)
	}
}

func TestRelationMigration(t *testing.T) {
	ctx := t.Context()
	c := testdb.New(t)()
	defer c.Close(ctx)
	d, err := config.Load("../../examples/sales/relations.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Run(ctx, c, d, true); err != nil {
		t.Fatal(err)
	}
	delete(d.Relations, "duplicate")
	for _, apply := range []bool{false, true} {
		if _, err = Run(ctx, c, d, apply); err == nil {
			t.Fatal("removed a relation without migration")
		}
	}
}
