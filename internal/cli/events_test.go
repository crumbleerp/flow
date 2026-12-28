package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/crumbleerp/flow"
	"github.com/crumbleerp/flow/internal/testdb"
)

type eventOutput struct{ bytes.Buffer }

var errOutput = errors.New("output closed")

func (o *eventOutput) Write(data []byte) (int, error) {
	if o.Len() > 0 {
		return 0, errOutput
	}
	return o.Buffer.Write(data)
}

func TestEvents(t *testing.T) {
	c := testdb.New(t)()
	defer c.Close(context.Background())
	t.Setenv("FLOW_DATABASE_URL", testdb.URL(c))
	var buf bytes.Buffer
	run := func(args ...string) {
		t.Helper()
		cmd := New()
		buf.Reset()
		cmd.SetOut(&buf)
		cmd.SetArgs(args)
		if err := cmd.ExecuteContext(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	run("migrate", "apply", "-c", "../../examples/sales/flow.yaml")
	run("records", "create", "sales", "--set", "name=Alex")
	run("events", "list", "--after", "1", "--name", "stage.*", "--board", "sales", "--limit", "1")
	var page []flow.Event
	if err := json.Unmarshal(buf.Bytes(), &page); err != nil || len(page) != 1 || page[0].Name != "stage.entered" || page[0].Cursor != 3 {
		t.Fatal(page, err)
	}
	cmd := New()
	output := &eventOutput{}
	cmd.SetOut(output)
	cmd.SetArgs([]string{"events", "watch", "--after", "0", "--consumer", "cli"})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := cmd.ExecuteContext(ctx); !errors.Is(err, errOutput) {
		t.Fatal(err)
	}
	var e flow.Event
	if err := json.Unmarshal(output.Bytes(), &e); err != nil || e.Name != "record.created" {
		t.Fatal(e, err)
	}
	var saved flow.Cursor
	if err := c.QueryRow(ctx, "SELECT cursor FROM flow.subscriptions WHERE name='cli'").Scan(&saved); err != nil || saved != e.Cursor {
		t.Fatal(saved, err)
	}
}
