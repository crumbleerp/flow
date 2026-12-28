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
