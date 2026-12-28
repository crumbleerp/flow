package graphql

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	g "github.com/ccbrown/api-fu/graphql"
	"github.com/ccbrown/api-fu/graphql/schema/introspection"
	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/internal/engine"
	"github.com/crumbleerp/flow/internal/migration"
	"github.com/crumbleerp/flow/internal/testdb"
	"github.com/jackc/pgx/v5"
)

func setup(t *testing.T) (*engine.App, *pgx.Conn) {
	t.Helper()
	c := testdb.New(t)()
	t.Cleanup(func() { c.Close(context.Background()) })
	d, err := config.Load("../../examples/sales/access.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = migration.Run(t.Context(), c, d, true); err != nil {
		t.Fatal(err)
	}
	a, err := engine.Open(t.Context(), testdb.URL(c))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	return a, c
}

func login(t *testing.T, a *engine.App, role string) string {
	t.Helper()
	key, err := a.Login(t.Context(), engine.Login{External: role, Assign: []string{role}})
	if err != nil {
		t.Fatal(err)
	}
	return key.Secret
}

func TestGenerated(t *testing.T) {
	host, _ := setup(t)
	run := func(role, query string, vars object, wantError bool) object {
		t.Helper()
		a := host.WithKey(login(t, host, role))
		cat, err := a.Catalog(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		s, err := build(a, cat)
		if err != nil {
			t.Fatal(err)
		}
		res := g.Execute(&g.Request{Schema: s, Context: t.Context(), Query: query, VariableValues: vars})
		if (len(res.Errors) > 0) != wantError {
			t.Fatal(res.Errors)
		}
		if wantError {
			return nil
		}
		raw, err := json.Marshal(res.Data)
		if err != nil {
			t.Fatal(err)
		}
		var data object
		if err = json.Unmarshal(raw, &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	data := run("reader", string(introspection.Query), nil, false)
	raw, _ := json.Marshal(data)
	if strings.Contains(string(raw), `"amount"`) || !strings.Contains(string(raw), `"Stage_sales"`) || !strings.Contains(string(raw), `"mutationType":null`) {
		t.Fatal("incorrect introspection")
	}
	run("reader", "{list_sales{fields{amount}}}", nil, true)
	run("admin", `mutation{create_sales(fields:{name:"A",status:won}){id}}`, nil, true)
	r := run("admin", `mutation{create_sales(fields:{name:"A",amount:10,email:"a@example.org"}){id stage fields{amount status}}}`, nil, false)["create_sales"].(object)
	if r["stage"] != "queue" || r["fields"].(object)["status"] != "pending" {
		t.Fatal(r)
	}
	updated := run("admin", `mutation($id:ID!, $patch:Edit_sales!){edit_sales(id:$id,version:1,fields:$patch){version fields{email}}}`, object{"id": r["id"], "patch": object{"email": nil}}, false)
	if updated["edit_sales"].(object)["fields"].(object)["email"] != nil {
		t.Fatal(updated)
	}
	vars := object{"id": r["id"]}
	run("manager", `mutation($id:ID!){move_sales(id:$id,version:2,stage:processing){id}}`, vars, false)
	run("admin", `mutation($id:ID!){move_sales(id:$id,version:2,stage:rejected){id}}`, vars, true)
	list := run("manager", `{list_sales(where:{amount:{gte:10},status:{in:[processing,won]}},orderBy:[amount_desc]){stage fields{amount}}}`, nil, false)
	if len(array(list["list_sales"])) != 1 {
		t.Fatal(list)
	}
}
