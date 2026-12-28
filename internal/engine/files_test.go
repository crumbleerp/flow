package engine_test

import (
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/crumbleerp/flow"
	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/internal/migration"
	"github.com/crumbleerp/flow/internal/testdb"
	"github.com/crumbleerp/flow/schema"
	"github.com/jackc/pgx/v5"
)

func storageApp(t *testing.T) (*flow.App, *pgx.Conn) {
	endpoint := os.Getenv("FLOW_TEST_S3")
	if endpoint == "" {
		t.Skip("set FLOW_TEST_S3 for an isolated S3 bucket named flow")
	}
	_, c := setup(t)
	d, err := config.Load("../../examples/sales/files.yaml")
	if err != nil {
		t.Fatal(err)
	}
	d.Storage.S3.Endpoint = endpoint
	d.Services["team"] = schema.Service{Roles: []string{"contributor"}, Default: "contributor"}
	if _, err = migration.Run(t.Context(), c, d, true); err != nil {
		t.Fatal(err)
	}
	app, err := flow.OpenWithStorage(t.Context(), testdb.URL(c), flow.Credentials{Access: os.Getenv("FLOW_S3_ACCESS_KEY"), Secret: os.Getenv("FLOW_S3_SECRET_KEY")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	return app, c
}
func put(t *testing.T, url, body, media string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "PUT", url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", media)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal("PUT failed")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
}
func upload(t *testing.T, a *flow.App, scope flow.Scope) flow.Ticket {
	t.Helper()
	ctx := t.Context()
	ticket, err := a.Upload(ctx, flow.Upload{Scope: scope, Name: "notes.txt", Type: "text/plain", Size: 5})
	if err != nil {
		t.Fatal(err)
	}
	put(t, ticket.URL, "hello", "text/plain")
	if _, err = a.Confirm(ctx, ticket.ID); err != nil {
		t.Fatal(err)
	}
	return ticket
}
func TestCardFile(t *testing.T) {
	a, _ := storageApp(t)
	ctx := t.Context()
	key, err := a.Login(ctx, flow.Login{External: "u", Assign: []string{"contributor"}})
	if err != nil {
		t.Fatal(err)
	}
	user := a.WithKey(key.Secret)
	id := lead(t, a, "", 1)
	scope := flow.Scope{Type: "card", ID: string(id)}
	ticket := upload(t, user, scope)
	put(t, ticket.URL, "other", "text/plain")
	if _, err = user.Confirm(ctx, ticket.ID); err != nil {
		t.Fatal(err)
	}
	files, err := user.Files(ctx, id, "", 10)
	if err != nil || len(files) != 1 || files[0].Name != "notes.txt" {
		t.Fatal(files, err)
	}
	link, err := user.Download(ctx, ticket.ID)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(link.URL)
	if err != nil {
		t.Fatal("download failed")
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil || string(raw) != "hello" {
		t.Fatal(resp.StatusCode, err)
	}
	if _, err = a.Archive(ctx, id, 1); err != nil {
		t.Fatal(err)
	}
	if _, err = user.Download(ctx, ticket.ID); !errors.Is(err, flow.ErrMissing) {
		t.Fatal(err)
	}
	if _, err = a.Restore(ctx, id, 2); err != nil {
		t.Fatal(err)
	}
	if err = user.DeleteFile(ctx, ticket.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = user.Download(ctx, ticket.ID); !errors.Is(err, flow.ErrMissing) {
		t.Fatal(err)
	}
	events, err := user.Events(ctx, flow.Filter{Name: "attachment.*", Record: id}, 0, 10)
	if err != nil || len(events) != 2 || events[0].Attachment != ticket.ID {
		t.Fatal(events, err)
	}
}
