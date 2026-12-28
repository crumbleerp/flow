package engine_test

import (
	"testing"

	"github.com/crumbleerp/flow"
)

func TestQuery(t *testing.T) {
	app, _ := setup(t)
	ctx := t.Context()
	sales := app.Records("sales")
	for i, name := range []string{"C", "A", "B", "outside"} {
		_, err := sales.Create(ctx, flow.Create{Fields: flow.Fields{"name": name, "amount": i * 5000, "verified": i != 3}})
		if err != nil {
			t.Fatal(err)
		}
	}
	base := sales.Query().Stage("queue").Where("record.verified")
	qualified := base.Where("record.amount >= 5000").OrderBy("-amount")
	rows, err := qualified.Limit(1).Get(ctx)
	if err != nil || len(rows) != 1 || rows[0].Fields["name"] != "B" {
		t.Fatal(rows, err)
	}
	rows, err = base.Get(ctx)
	if err != nil || len(rows) != 3 || rows[0].Fields["name"] != "C" {
		t.Fatal(rows, err)
	}
	for _, q := range []flow.Query{base.Where(""), base.OrderBy("unknown"), base.OrderBy("name").OrderBy("-name"), base.Where("record.bad == 1")} {
		if _, err := q.Get(ctx); err == nil {
			t.Fatal("invalid query accepted")
		}
	}
}
