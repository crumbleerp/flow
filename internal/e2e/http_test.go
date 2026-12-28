package e2e

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestHTTP(t *testing.T) {
	s := start(t, sales)
	reader := s.login(t, "reader")
	manager := s.login(t, "manager")
	const doc = `{"query":"{revision}"}`
	const stream = `{"query":"subscription{events{name}}"}`
	for _, tc := range []struct {
		name, body, key, accept string
		status                  int
	}{
		{"OK", doc, s.admin, "", 200},
		{"anonymous", doc, "", "", 401},
		{"missingSession", doc, "invalid", "", 401},
		{"empty", "", s.admin, "", 400},
		{"brokenJSON", "{", s.admin, "", 400},
		{"twoDocuments", doc + doc, s.admin, "", 400},
		{"oversizeEnvelope", doc + strings.Repeat(" ", 1<<20), s.admin, "", 400},
		{"oversizeQuery", `{"query":"` + strings.Repeat(" ", 65536) + `{revision}"}`, s.admin, "", 400},
		{"invalidGraphQL", `{"query":"{"}`, s.admin, "", 400},
		{"invalidVariables", `{"query":"{revision}","variables":[]}`, s.admin, "", 400},
		{"unknown", `{"query":"{unknown}"}`, s.admin, "", 400},
		{"managed", `{"query":"mutation{create_sales(fields:{status:won}){id}}"}`, s.admin, "", 400},
		{"privateField", `{"query":"{list_sales{fields{amount}}}"}`, reader.Secret, "", 400},
		{"privateSort", `{"query":"{list_sales(orderBy:[amount_desc]){id}}"}`, reader.Secret, "", 400},
		{"privateFilter", `{"query":"{list_sales(where:{amount:{gte:1}}){id}}"}`, reader.Secret, "", 400},
		{"readerCreate", `{"query":"mutation{create_sales{id}}"}`, reader.Secret, "", 400},
		{"managerDelete", `{"query":"mutation{delete(id:\\"x\\",version:1){status}}"}`, manager.Secret, "", 400},
		{"readerEvents", `{"query":"{events{name}}"}`, reader.Secret, "", 400},
		{"jsonSubscription", stream, s.admin, "application/json", 406},
		{"wrongStreamType", stream, s.admin, "text/event-stream-extra", 406},
		{"declinedStream", stream, s.admin, "text/event-stream;q=0", 406},
		{"weightedStream", stream, s.admin, "application/json, text/event-stream;q=0.5", 200},
		{"caseStream", stream, s.admin, "Text/Event-Stream", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequestWithContext(t.Context(), "POST", s.url, strings.NewReader(tc.body))
			if err != nil {
				t.Fatal(err)
			}
			if tc.key != "" {
				req.Header.Set("Authorization", "Bearer "+tc.key)
			}
			req.Header.Set("Accept", tc.accept)
			req.Header.Set("Content-Type", "application/json")
			res, err := s.client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != tc.status || res.Header.Get("Cache-Control") != "private, no-store" {
				t.Fatalf("got %d, want %d", res.StatusCode, tc.status)
			}
		})
	}
	for _, method := range []string{"GET", "PUT", "DELETE", "PATCH"} {
		t.Run(method, func(t *testing.T) {
			req, _ := http.NewRequestWithContext(t.Context(), method, s.url, nil)
			r, err := s.client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Body.Close()
			if r.StatusCode != 405 || r.Header.Get("Allow") != "POST" {
				t.Fatal(r.Status)
			}
		})
	}
}

func TestSessions(t *testing.T) {
	s := start(t, sales)
	key := s.login(t, "manager")
	s.create(t, object{"name": "Upper", "amount": 1000})
	s.create(t, object{"name": "Visible", "amount": 999})
	q := `{list_sales(orderBy:[name_asc]){fields{name amount}}}`
	rows := s.query(t, key.Secret, q, nil)["list_sales"].([]any)
	if len(rows) != 2 || rows[0].(object)["fields"].(object)["amount"] != nil || rows[1].(object)["fields"].(object)["amount"] != float64(999) {
		t.Fatal(rows)
	}
	restricted := s.query(t, key.Secret, `{list_sales(where:{amount:{gte:0}},limit:1){fields{name}}}`, nil)["list_sales"].([]any)
	if len(restricted) != 1 || restricted[0].(object)["fields"].(object)["name"] != "Visible" {
		t.Fatal(restricted)
	}
	var replacement session
	if err := json.Unmarshal([]byte(s.cli(t, "keys", "rotate", key.Key.ID)), &replacement); err != nil {
		t.Fatal(err)
	}
	invalid := func(secret string) {
		res, err := s.post(t.Context(), secret, q, nil, "application/json")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != 401 {
			t.Fatal(res.Status)
		}
	}
	invalid(key.Secret)
	s.query(t, replacement.Secret, q, nil)
	s.cli(t, "keys", "revoke", key.Key.ID)
	invalid(replacement.Secret)
}

func TestStreamResume(t *testing.T) {
	s := start(t, sales)
	key := s.login(t, "manager")
	subscribe := func(after any) (io.ReadCloser, *bufio.Scanner) {
		res, err := s.post(t.Context(), key.Secret, `subscription($after:String){events(name:"record.created",after:$after){cursor record payload}}`, object{"after": after}, "text/event-stream")
		if err != nil {
			t.Fatal(err)
		}
		scanner := bufio.NewScanner(res.Body)
		if res.StatusCode != 200 || !scanner.Scan() || scanner.Text() != ": ready" {
			res.Body.Close()
			t.Fatal(res.Status, scanner.Text())
		}
		return res.Body, scanner
	}
	next := func(scan *bufio.Scanner, id any) string {
		for scan.Scan() {
			line := scan.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			var msg response
			if err := json.Unmarshal([]byte(line[6:]), &msg); err != nil || len(msg.Errors) > 0 {
				t.Fatal(err, msg)
			}
			e := msg.Data["events"].(object)
			if e["record"] != id || len(e["payload"].(object)) != 0 {
				t.Fatal(e)
			}
			return e["cursor"].(string)
		}
		t.Fatal(scan.Err())
		return ""
	}
	body, scan := subscribe(nil)
	defer body.Close()
	s.create(t, object{"name": "hidden", "amount": 1500})
	cursor := next(scan, s.create(t, object{"name": "first"})["id"])
	body.Close()
	second := s.create(t, object{"name": "second"})
	body, scan = subscribe(cursor)
	defer body.Close()
	if next(scan, second["id"]) == cursor {
		t.Fatal("repeated cursor")
	}
	s.cli(t, "keys", "revoke", key.Key.ID)
	s.create(t, object{"name": "after revoke"})
	for scan.Scan() {
		if strings.Contains(scan.Text(), `"record":`) {
			t.Fatal("delivery after revoke")
		}
		if scan.Text() == "event: complete" {
			return
		}
	}
	t.Fatal("expected stream termination", scan.Err())
}
