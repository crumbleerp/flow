package expression_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/crumbleerp/flow/expression"
	"github.com/crumbleerp/flow/internal/testdb"
)

func TestSQL(t *testing.T) {
	ctx := t.Context()
	c := testdb.New(t)()
	defer c.Close(context.Background())
	for _, record := range []map[string]any{
		{}, {"amount": 0, "verified": false, "name": "", "tags": []any{}},
		{"amount": json.Number("9007199254740993"), "verified": true, "name": "Илья", "tags": []any{"a", "b"}},
	} {
		for _, source := range []string{
			`record.amount >= 0 && record.verified`, `record.amount > 9007199254740992`,
			`!record.verified || record.amount < -2.5`, `record.verified != false`,
			`exists(record.amount)`, `empty(record.name)`, `length(record.name) == 4`,
			`length(record.tags) > 0`, `empty([])`, `contains([], "x")`, `record.amount not in []`,
			`record.name not in ["abc","xy"]`, `record.amount in [0,1,2]`, `record.verified in [true,false]`,
			`"a" in record.tags`, `contains(record.tags,"b")`, `contains(record.name,"ль")`,
			`startsWith(record.name,"И")`, `record.name == "a' OR true --"`, `record.name > "Z"`,
		} {
			p, err := expression.Compile(source, fields)
			if err != nil {
				t.Fatal(source, err)
			}
			want, err := p.Match(record)
			if err != nil {
				t.Fatal(source, err)
			}
			sql, args, err := p.SQL("d", 1)
			if err != nil || strings.Contains(sql, "OR true --") {
				t.Fatal(sql, err)
			}
			var got bool
			err = c.QueryRow(ctx, "SELECT "+sql+" FROM jsonb_to_record($1) AS d(amount numeric,verified boolean,name text,tags text[])", append([]any{record}, args...)...).Scan(&got)
			if err != nil || got != want {
				t.Fatalf("%s: got %v want %v, %s: %v", source, got, want, sql, err)
			}
		}
	}
}
