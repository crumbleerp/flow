package graphql

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/crumbleerp/flow/internal/engine"
)

func TestStream(t *testing.T) {
	host, _ := setup(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	server := httptest.NewServer(New(host))
	defer server.Close()
	cred, err := host.Login(ctx, engine.Login{External: "agent", Assign: []string{"manager"}})
	if err != nil {
		t.Fatal(err)
	}
	const doc = `subscription Watch($name:String!){change:events(name:$name,board:sales,after:"0"){cursor name payload stage}}`
	raw, _ := json.Marshal(object{"query": doc, "variables": object{"name": "stage.entered"}})
	req, err := http.NewRequestWithContext(ctx, "POST", server.URL, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+cred.Secret)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	create := func(amount int) engine.Record {
		t.Helper()
		r, err := host.Records("sales").Create(ctx, engine.Create{Fields: engine.Fields{"name": "secret", "amount": amount}})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	create(2000)
	rec := create(10)
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	scanner := bufio.NewScanner(resp.Body)
	frame := func() string {
		t.Helper()
		var lines []string
		for scanner.Scan() {
			if scanner.Text() == "" {
				return strings.Join(lines, "\n")
			}
			lines = append(lines, scanner.Text())
		}
		t.Fatalf("unexpected stream end %v %v %v", resp.Status, lines, scanner.Err())
		return ""
	}
	if msg := frame(); msg != ": ready" {
		t.Fatal(msg)
	}
	first := frame()
	if !strings.Contains(first, `"stage":"queue"`) || !strings.Contains(first, `"payload":{}`) || !strings.Contains(first, `"change"`) {
		t.Fatal(first)
	}
	if _, err = host.Records("sales").Move(ctx, rec.ID, engine.Move{Version: 1, Stage: "processing"}); err != nil {
		t.Fatal(err)
	}
	if live := frame(); !strings.Contains(live, `"stage":"processing"`) {
		t.Fatal(live)
	}
	if err = host.Revoke(ctx, cred.Key.ID); err != nil {
		t.Fatal(err)
	}
	create(20)
	if msg := frame(); !strings.Contains(msg, "errors") || strings.Contains(msg, "secret") {
		t.Fatal(msg)
	}
	if msg := frame(); !strings.Contains(msg, "complete") {
		t.Fatal(msg)
	}
}

func TestReplay(t *testing.T) {
	host, _ := setup(t)
	h := New(host)
	manager := login(t, host, "manager")
	reader := login(t, host, "reader")
	if _, err := host.Records("sales").Create(t.Context(), engine.Create{Fields: engine.Fields{"name": "private"}}); err != nil {
		t.Fatal(err)
	}
	call := func(key, q string, status int) string {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, request(t, key, q))
		if w.Code != status {
			t.Fatal(w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	const q = `{events(name:"stage.*",board:sales,limit:1){name cursor payload}}`
	if msg := call(manager, q, 200); !strings.Contains(msg, "stage.entered") || strings.Contains(msg, "private") {
		t.Fatal(msg)
	}
	call(reader, q, 400)
	call(reader, `subscription{events{name}}`, 400)
	call(manager, `subscription{events{name}}`, 406)
}
