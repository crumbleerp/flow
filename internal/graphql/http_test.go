package graphql

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ccbrown/api-fu/graphql/schema/introspection"
	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/internal/engine"
	"github.com/crumbleerp/flow/internal/migration"
	"github.com/crumbleerp/flow/schema"
)

func request(t *testing.T, key, query string) *http.Request {
	t.Helper()
	raw, err := json.Marshal(object{"query": query})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequestWithContext(t.Context(), "POST", "/graphql", bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	if key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	return r
}

func TestHTTP(t *testing.T) {
	host, c := setup(t)
	h := New(host)
	call := func(key, q string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, request(t, key, q))
		if w.Code != status {
			t.Fatalf("%d %.400s", w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	reader := login(t, host, "reader")
	admin := login(t, host, "admin")
	for query, want := range map[string]string{
		`mutation{create_sales(fields:{amount:10}){id}}`:          "fields.name",
		`mutation{create_sales(fields:{name:"x",amount:-1}){id}}`: "fields.amount",
		`{get_sales(id:"bad"){id}}`:                               "invalid identifier",
		`{list_sales(limit:1001){id}}`:                            "limit",
	} {
		if got := call(admin, query, 200); !strings.Contains(got, "INVALID_INPUT") || !strings.Contains(got, want) {
			t.Fatal(got)
		}
	}
	for _, token := range []string{"", "invalid"} {
		call(token, "{revision}", 401)
	}
	call(reader, string(introspection.Query), 200)
	call(reader, "{list_sales{fields{email}}}", 400)
	call(reader, "mutation{create_sales(fields:{name:\"x\"}){id}}", 400)
	q := `{__type(name:"Fields_sales"){fields{name}}}`
	if strings.Contains(call(admin, q, 200), "priority") {
		t.Fatal("unexpected priority")
	}
	d, err := config.Load("../../examples/sales/access.yaml")
	if err != nil {
		t.Fatal(err)
	}
	d.Schemas["lead"].Fields["priority"] = schema.Field{Type: "string"}
	if _, err = migration.Run(t.Context(), c, d, true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(call(admin, q, 200), "priority") || strings.Contains(call(reader, q, 200), "priority") {
		t.Fatal("stale or shared schema")
	}
	key, err := host.Login(t.Context(), engine.Login{External: "temporary", Assign: []string{"reader"}})
	if err != nil {
		t.Fatal(err)
	}
	if err = host.Grant(t.Context(), key.Key.Subject, nil); err != nil {
		t.Fatal(err)
	}
	call(key.Secret, "{list_sales{id}}", 400)
	if err = host.Revoke(t.Context(), key.Key.ID); err != nil {
		t.Fatal(err)
	}
	call(key.Secret, "{revision}", 401)
}

func TestPortalCompletion(t *testing.T) {
	host, c := setup(t)
	ctx := t.Context()
	d, err := config.Load("../../examples/sales/access.yaml")
	if err != nil {
		t.Fatal(err)
	}
	contracts, err := config.Load("../../examples/workflow/contracts.yaml")
	if err != nil {
		t.Fatal(err)
	}
	d.Schemas["contract"] = contracts.Schemas["contract"]
	for id, b := range contracts.Boards {
		d.Boards[id] = b
	}
	d.Roles["team"] = schema.Role{Boards: map[string]schema.Grant{
		"contracts": {Allow: []string{"view"}}, "finance": {Allow: []string{"view", "move"}},
	}}
	if _, err = migration.Run(ctx, c, d, true); err != nil {
		t.Fatal(err)
	}
	board := host.Records("contracts")
	r, err := board.Create(ctx, engine.Create{Fields: engine.Fields{"title": "A", "amount": 15}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = board.Move(ctx, r.ID, engine.Move{Stage: "review", Version: 1}); err != nil {
		t.Fatal(err)
	}
	token := login(t, host, "team")
	call := func(q string) string {
		t.Helper()
		w := httptest.NewRecorder()
		New(host).ServeHTTP(w, request(t, token, q))
		if w.Code != 200 || strings.Contains(w.Body.String(), "errors") {
			t.Fatal(w.Body.String())
		}
		return w.Body.String()
	}
	q := `{list_contracts{review{branches{board outcome}}}}`
	if msg := call(q); strings.Contains(msg, "legal") || !strings.Contains(msg, "finance") {
		t.Fatal(msg)
	}
	if msg := call(`mutation{move_finance(id:"` + string(r.ID) + `",version:2,stage:verified){stage version}}`); !strings.Contains(msg, "verified") {
		t.Fatal(msg)
	}
	if msg := call(q); !strings.Contains(msg, "verified") {
		t.Fatal(msg)
	}
	if msg := call("{list_finance{id}}"); !strings.Contains(msg, `"list_finance":[]`) {
		t.Fatal(msg)
	}
}

func TestIssuer(t *testing.T) {
	host, _ := setup(t)
	issuer, err := host.CreateIssuer(t.Context(), engine.Issuer{Name: "site", Service: "website", Delegate: []string{"reader"}})
	if err != nil {
		t.Fatal(err)
	}
	call := func(token, q string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		New(host).ServeHTTP(w, request(t, token, q))
		if w.Code != status {
			t.Fatalf("status %d, expected %d", w.Code, status)
		}
		return w.Body.String()
	}
	query := `mutation{login(external:"42",scope:["reader"],ttl:60){subject secret expires}}`
	call(issuer.Secret, "{list_sales{id}}", 400)
	if !strings.Contains(call(issuer.Secret, `mutation{login(external:"42",assign:["manager"]){secret}}`, 200), "FORBIDDEN") {
		t.Fatal("unexpected grant")
	}
	if !strings.Contains(call(issuer.Secret, `mutation{login(external:"42",ttl:0){secret}}`, 200), "INVALID_INPUT") {
		t.Fatal("unexpected lifetime")
	}
	var subject string
	for range 2 {
		var res struct {
			Data struct {
				Login struct{ Subject, Secret, Expires string }
			}
		}
		if err := json.Unmarshal([]byte(call(issuer.Secret, query, 200)), &res); err != nil {
			t.Fatal(err)
		}
		key := res.Data.Login
		if key.Secret == "" || key.Subject == "" || key.Expires == "" || subject != "" && key.Subject != subject {
			t.Fatal("expected session with stable identity")
		}
		subject = key.Subject
		call(key.Secret, query, 400)
		call(key.Secret, "{list_sales{id}}", 200)
	}
	if err := host.Revoke(t.Context(), issuer.Key.ID); err != nil {
		t.Fatal(err)
	}
	call(issuer.Secret, query, 401)
}
