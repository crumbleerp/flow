package e2e

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAttachments(t *testing.T) {
	endpoint := os.Getenv("FLOW_TEST_S3")
	if endpoint == "" {
		t.Skip("requires a disposable S3 endpoint")
	}
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../examples/sales")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "files.yaml")
	config, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte(strings.Replace(string(config), "http://127.0.0.1:9000", endpoint, 1)), 0600); err != nil {
		t.Fatal(err)
	}
	s := start(t, path)
	card := s.create(t, object{"name": "Files"})
	upload := func(scope, body string) object {
		t.Helper()
		q := `mutation($id:ID!){upload(scope:{type:` + scope + `,id:$id},name:"notes.txt",type:"text/plain",size:5){id url}}`
		ticket := s.query(t, s.admin, q, card)["upload"].(object)
		req, err := http.NewRequestWithContext(t.Context(), "PUT", ticket["url"].(string), strings.NewReader(body))
		if err != nil {
			t.Fatal("invalid upload URL")
		}
		req.Header.Set("Content-Type", "text/plain")
		res, err := s.client.Do(req)
		if err != nil {
			t.Fatal("PUT failed")
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatal(res.Status)
		}
		return object{"id": ticket["id"]}
	}
	const confirm = `mutation($id:ID!){confirm(id:$id){id size}}`
	const post = `mutation($id:ID!,$file:ID!){post(scope:{type:record,id:$id},content:[{type:file,attachment:$file}]){id}}`
	s.fail(t, "INVALID_ATTACHMENT", confirm, upload("card", "abc"))
	direct := upload("card", "hello")
	media := upload("record", "world")
	for _, file := range []object{direct, media} {
		s.query(t, s.admin, confirm, file)
		s.query(t, s.admin, confirm, file)
	}
	s.fail(t, "INVALID_ATTACHMENT", post, object{"id": card["id"], "file": direct["id"]})
	s.query(t, s.admin, post, object{"id": card["id"], "file": media["id"]})
	files := s.query(t, s.admin, `query($id:ID!){files(record:$id){id}}`, card)["files"].([]any)
	if len(files) != 1 || files[0].(object)["id"] != direct["id"] {
		t.Fatal(files)
	}
	for i, f := range []object{direct, media} {
		info := s.query(t, s.admin, `query($id:ID!){download(id:$id){url}}`, f)["download"].(object)
		res, err := s.client.Get(info["url"].(string))
		if err != nil {
			t.Fatal("GET failed")
		}
		data, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || string(data) != []string{"hello", "world"}[i] {
			t.Fatal("content mismatch")
		}
	}
	s.query(t, s.admin, `mutation($id:ID!){deleteFile(id:$id)}`, direct)
	s.fail(t, "NOT_FOUND", `query($id:ID!){download(id:$id){url}}`, direct)
}
