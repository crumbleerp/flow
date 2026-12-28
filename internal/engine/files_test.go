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

func TestMedia(t *testing.T) {
	a, _ := storageApp(t)
	ctx := t.Context()
	issuer, err := a.CreateIssuer(ctx, flow.Issuer{Name: "team", Service: "team", Delegate: []string{"contributor"}})
	if err != nil {
		t.Fatal(err)
	}
	key, err := a.WithKey(issuer.Secret).Login(ctx, flow.Login{External: "u"})
	if err != nil {
		t.Fatal(err)
	}
	u := a.WithKey(key.Secret)
	guest, err := a.Login(ctx, flow.Login{External: "guest", Assign: []string{"reader"}})
	if err != nil {
		t.Fatal(err)
	}
	v := a.WithKey(guest.Secret)
	id := lead(t, a, "", 10)
	r, err := a.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	card := upload(t, u, flow.Scope{Type: "card", ID: string(id)})
	if _, err = v.Download(ctx, card.ID); err == nil {
		t.Fatal("reader downloaded card file")
	}
	for _, scope := range []flow.Scope{{Type: "instance"}, {Type: "service", ID: "team"}, {Type: "record", ID: string(id)}, {Type: "placement", ID: string(r.Placements[0].ID)}} {
		ticket := upload(t, u, scope)
		part := flow.Part{Type: "file", Attachment: ticket.ID}
		if _, err = u.Download(ctx, ticket.ID); err == nil {
			t.Fatal("unbound download")
		}
		if _, err = u.Post(ctx, flow.Post{Scope: scope, Content: []flow.Part{part, {Type: "file", Attachment: card.ID}}}); !errors.Is(err, flow.ErrFile) {
			t.Fatal(err)
		}
		if _, err = u.Post(ctx, flow.Post{Scope: scope, Content: []flow.Part{{Type: "image", Attachment: ticket.ID}}}); !errors.Is(err, flow.ErrFile) {
			t.Fatal(err)
		}
		msg, err := u.Post(ctx, flow.Post{Scope: scope, Content: []flow.Part{{Type: "text", Text: "review"}, part}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = v.Download(ctx, ticket.ID); err == nil {
			t.Fatal("reader downloaded media")
		}
		if _, err = u.Download(ctx, ticket.ID); err != nil {
			t.Fatal(err)
		}
		if _, err = u.Post(ctx, flow.Post{Scope: scope, Content: []flow.Part{part}}); err == nil {
			t.Fatal("reused media")
		}
		page, err := u.Files(ctx, id, "", 10)
		if err != nil || len(page) != 1 || page[0].ID != card.ID {
			t.Fatal(page, err)
		}
		if _, err = u.DeleteComment(ctx, msg.ID, 1); err != nil {
			t.Fatal(err)
		}
		if _, err = u.Download(ctx, ticket.ID); err == nil {
			t.Fatal("deleted media")
		}
	}
	ev, err := u.Events(ctx, flow.Filter{Name: "attachment.created"}, 0, 20)
	if err != nil || len(ev) != 5 || ev[1].Comment == "" {
		t.Fatal(ev, err)
	}

}
func TestNoStorage(t *testing.T) {
	a, _ := setup(t)
	_, err := a.Post(t.Context(), flow.Post{Scope: flow.Scope{Type: "instance"}, Content: []flow.Part{{Type: "text", Text: "test"}, {Type: "image", Attachment: "id"}}})
	if !errors.Is(err, flow.ErrDisabled) {
		t.Fatal(err)
	}
}

func TestCleanup(t *testing.T) {
	a, c := storageApp(t)
	ctx := t.Context()
	id := lead(t, a, "", 10)
	scope := flow.Scope{Type: "card", ID: string(id)}
	kept := upload(t, a, scope)
	removed := upload(t, a, scope)
	if err := a.DeleteFile(ctx, removed.ID); err != nil {
		t.Fatal(err)
	}
	draft := upload(t, a, flow.Scope{Type: "instance"})
	if _, err := a.Archive(ctx, id, 1); err != nil {
		t.Fatal(err)
	}
	if n, err := a.Cleanup(ctx, 10); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if _, err := c.Exec(ctx, "UPDATE flow.files SET expires=now()-interval '2 days',ready=now()-interval '2 days',removed=CASE WHEN removed IS NOT NULL THEN now()-interval '2 days' END"); err != nil {
		t.Fatal(err)
	}
	if n, err := a.Cleanup(ctx, 10); err != nil || n != 3 {
		t.Fatal(n, err)
	}
	if n, err := a.Cleanup(ctx, 10); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if _, err := a.Confirm(ctx, draft.ID); err == nil {
		t.Fatal("purged upload")
	}
	if _, err := a.Restore(ctx, id, 2); err != nil {
		t.Fatal(err)
	}
	link, err := a.Download(ctx, kept.ID)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(link.URL)
	if err != nil {
		t.Fatal("download failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode)
	}
}

func TestUploadVerification(t *testing.T) {
	a, c := storageApp(t)
	ctx := t.Context()
	id := lead(t, a, "", 10)
	in := flow.Upload{Scope: flow.Scope{Type: "card", ID: string(id)}, Name: "bad.png", Size: 5, Type: "image/png"}
	ticket, err := a.Upload(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	put(t, ticket.URL, "hello", in.Type)
	if _, err = a.Confirm(ctx, ticket.ID); !errors.Is(err, flow.ErrFile) {
		t.Fatal(err)
	}
	in.Type = "text/plain"
	ticket, err = a.Upload(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	put(t, ticket.URL, "hello", in.Type)
	if _, err = c.Exec(ctx, "UPDATE flow.files SET expires=now()-interval '1 second' WHERE id=$1", ticket.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Confirm(ctx, ticket.ID); !errors.Is(err, flow.ErrFile) {
		t.Fatal(err)
	}
	if page, err := a.Files(ctx, id, "", 10); err != nil || len(page) != 0 {
		t.Fatal(page, err)
	}
	d, err := config.Load("../../examples/sales/files.yaml")
	if err != nil {
		t.Fatal(err)
	}
	d.Storage.S3.Bucket = "another-bucket"
	d.Services["team"] = schema.Service{Roles: []string{"contributor"}, Default: "contributor"}
	if _, err = migration.Run(ctx, c, d, true); err == nil {
		t.Fatal("accepted a bucket switch")
	}
}
