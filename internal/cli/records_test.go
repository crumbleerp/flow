package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/crumbleerp/flow"
	"github.com/crumbleerp/flow/internal/testdb"
)

func TestRecords(t *testing.T) {
	c := testdb.New(t)()
	defer c.Close(context.Background())
	t.Setenv("FLOW_DATABASE_URL", testdb.URL(c))
	run := func(out any, args ...string) {
		t.Helper()
		cmd := New()
		var buf bytes.Buffer
		cmd.SetOut(&buf)
		cmd.SetArgs(args)
		if err := cmd.ExecuteContext(t.Context()); err != nil {
			t.Fatal(args, err)
		}
		if out != nil {
			if err := json.Unmarshal(buf.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	run(nil, "migrate", "apply", "-c", "../../examples/sales/flow.yaml")
	var rec flow.Record
	run(&rec, "records", "create", "sales", "--set", "name=Alex", "--set", "amount=100", "--set", "verified=false")
	id := string(rec.ID)
	run(&rec, "records", "move", id, "--board", "sales", "--version", "1", "--to", "processing")
	run(&rec, "records", "get", id)
	if rec.Version != 2 || rec.Fields["status"] != "processing" {
		t.Fatal(rec)
	}
	var rows []flow.Record
	run(&rows, "records", "list", "sales", "--stage", "processing", "--where", "record.amount >= 100 && !record.verified", "--order=-amount")
	if len(rows) != 1 || rows[0].ID != rec.ID {
		t.Fatal(rows)
	}
	run(&rows, "records", "list", "sales", "--stage", "queue")
	if len(rows) != 0 {
		t.Fatal(rows)
	}

	var sub flow.Record
	run(&sub, "records", "create", "sales", "--parent", id, "--set", "name=Child")
	run(&rows, "records", "list", "sales", "--linked", id, "--kind", "children")
	if len(rows) != 1 || rows[0].ID != sub.ID {
		t.Fatal(rows)
	}
	var edge flow.Relation
	run(&edge, "relations", "link", id, "--kind", "blocks", "--target", string(sub.ID))
	var edges []flow.Relation
	run(&edges, "relations", "list", string(sub.ID), "--kind", "blocked_by")
	if len(edges) != 1 || edges[0] != edge {
		t.Fatal(edges)
	}
	run(nil, "relations", "unlink", string(edge.ID))
	run(&edges, "relations", "list", id)
	if len(edges) != 1 || edges[0].Kind != "parent" {
		t.Fatal(edges)
	}
}

func TestInvalidPage(t *testing.T) {
	for _, args := range [][]string{
		{"records", "list", "sales", "--limit", "0"},
		{"records", "list", "sales", "--linked", "", "--kind", ""},
		{"relations", "list", "id", "--limit", "0"},
	} {
		cmd := New()
		cmd.SetArgs(args)
		if err := cmd.ExecuteContext(t.Context()); err == nil || !strings.Contains(err.Error(), "expected") {
			t.Fatal(args, err)
		}
	}
}
