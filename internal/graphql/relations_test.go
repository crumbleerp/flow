package graphql

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/internal/engine"
	"github.com/crumbleerp/flow/internal/migration"
)

func TestRelations(t *testing.T) {
	host, c := setup(t)
	ctx := t.Context()
	d, err := config.Load("../../examples/sales/relations.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = migration.Run(ctx, c, d, true); err != nil {
		t.Fatal(err)
	}
	h := New(host)
	call := func(key, query string, code int) string {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, request(t, key, query))
		if w.Code != code {
			t.Fatal(w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	reader := login(t, host, "reader")
	team := login(t, host, "coordinator")
	parent, err := host.Records("sales").Create(ctx, engine.Create{Fields: engine.Fields{"name": "parent"}})
	if err != nil {
		t.Fatal(err)
	}
	id := string(parent.ID)
	q := `mutation{create_sales(parent:"` + id + `", fields:{name:"subtask"}){id relations(kind:parent){kind target}}}`
	call(reader, q, 400)
	if msg := call(team, q, 200); !strings.Contains(msg, id) || strings.Contains(msg, "errors") {
		t.Fatal(msg)
	}
	page, err := host.Relations(ctx, parent.ID, engine.Links{})
	if err != nil || len(page) != 1 {
		t.Fatal(page, err)
	}
	child := string(page[0].Source)
	if msg := call(reader, `{list_sales(limit:2){id up:relations(kind:parent,limit:1){target} down:relations(kind:children,limit:1){source}}}`, 200); !strings.Contains(msg, `"target":"`+id+`"`) || !strings.Contains(msg, `"source":"`+child+`"`) || strings.Count(msg, `[]`) != 2 {
		t.Fatal(msg)
	}
	if msg := call(reader, `{list_sales(linked:{record:"`+id+`",kind:children}){fields{name}}}`, 200); !strings.Contains(msg, "subtask") {
		t.Fatal(msg)
	}
	q = `mutation{link(source:"` + id + `",kind:parent,target:"` + child + `"){kind}}`
	call(reader, q, 400)
	if msg := call(team, q, 200); !strings.Contains(msg, "CYCLE") {
		t.Fatal(msg)
	}
	if msg := call(team, strings.Replace(q, "kind:parent", "kind:duplicates", 1), 200); !strings.Contains(msg, `"kind":"duplicate"`) {
		t.Fatal(msg)
	}
	if msg := call(team, `mutation{unlink(id:"`+string(page[0].ID)+`"){id}}`, 200); !strings.Contains(msg, string(page[0].ID)) {
		t.Fatal(msg)
	}
	if msg := call(reader, `{relations(record:"`+id+`",kind:children){id}}`, 200); !strings.Contains(msg, `"relations":[]`) {
		t.Fatal(msg)
	}
}
