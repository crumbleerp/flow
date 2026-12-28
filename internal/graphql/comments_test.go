package graphql

import (
	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/internal/migration"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDiscussion(t *testing.T) {
	host, c := setup(t)
	d, err := config.Load("../../examples/sales/discussion.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = migration.Run(t.Context(), c, d, true); err != nil {
		t.Fatal(err)
	}
	h := New(host)
	call := func(key, query, want string) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, request(t, key, query))
		if !strings.Contains(w.Body.String(), want) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	key := login(t, host, "reviewer")
	q := `mutation{post(scope:{type:instance},content:[{type:text,text:"Review"}]){content{type text} version}}`
	call(key, q, `"text":"Review"`)
	call(login(t, host, "reader"), q, "errors")
	call(key, `mutation{upload(scope:{type:instance},name:"test.txt",type:"text/plain",size:5){id}}`, "ATTACHMENTS_DISABLED")
	call(key, `mutation{post(scope:{type:instance},content:[{type:image,attachment:"id"}]){id}}`, "ATTACHMENTS_DISABLED")
	call(login(t, host, "reader"), `{files(record:"id"){id}}`, "errors")
	call(key, `{comments(scope:{type:instance}){scope{type} replies}}`, `"replies":0`)
	call(key, `{events(name:"comment.created"){comment}}`, `"comment":"`)
}
