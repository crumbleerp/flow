package engine_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/crumbleerp/flow"
	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/internal/migration"
	"github.com/crumbleerp/flow/schema"
)

func TestPermissions(t *testing.T) {
	a, c := access(t)
	ctx := t.Context()
	issuer, err := a.CreateIssuer(ctx, flow.Issuer{Name: "website", Service: "website", Delegate: []string{"manager"}, Assign: true})
	if err != nil {
		t.Fatal(err)
	}
	session, err := a.WithKey(issuer.Secret).Login(ctx, flow.Login{External: "user", Assign: []string{"manager"}})
	if err != nil {
		t.Fatal(err)
	}
	u := a.WithKey(session.Secret)
	board := u.Records("sales")
	high, err := a.Records("sales").Create(ctx, flow.Create{Fields: flow.Fields{"name": "high", "amount": 1000, "email": "secret@example.org"}})
	if err != nil {
		t.Fatal(err)
	}
	low, err := board.Create(ctx, flow.Create{Fields: flow.Fields{"name": "low", "amount": 1}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = board.Create(ctx, flow.Create{Fields: flow.Fields{"name": "high", "amount": 1000}}); !errors.Is(err, flow.ErrDenied) {
		t.Fatal(err)
	}
	all, err := board.Query().Get(ctx)
	if err != nil || len(all) != 2 || len(all[0].Fields) != 2 || len(all[1].Fields) != 3 {
		t.Fatal(all, err)
	}
	page, err := board.Query().Where("record.amount >= 0").OrderBy("-amount").Limit(1).Get(ctx)
	if err != nil || len(page) != 1 || page[0].ID != low.ID {
		t.Fatal(page, err)
	}
	for _, query := range []flow.Query{board.Query().Where("exists(record.email)"), board.Query().OrderBy("email")} {
		if _, err = query.Get(ctx); !errors.Is(err, flow.ErrDenied) {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		r      flow.Record
		fields flow.Fields
	}{
		{low, flow.Fields{"amount": 1000}}, {low, flow.Fields{"email": "a@example.org"}}, {high, flow.Fields{"amount": 10}},
	} {
		if _, err = u.Edit(ctx, tc.r.ID, flow.Edit{Version: 1, Fields: tc.fields}); !errors.Is(err, flow.ErrDenied) {
			t.Fatal(err)
		}
	}
	if _, err = u.Delete(ctx, low.ID, 1); !errors.Is(err, flow.ErrDenied) {
		t.Fatal(err)
	}
	moved, err := board.Move(ctx, low.ID, flow.Move{Version: 1, Stage: "processing"})
	if err != nil || moved.Version != 2 || len(moved.Fields) != 3 {
		t.Fatal(moved, err)
	}
	if _, err = board.Move(ctx, high.ID, flow.Move{Version: 1, Stage: "processing"}); !errors.Is(err, flow.ErrDenied) {
		t.Fatal(err)
	}
	ev, err := a.Events(ctx, flow.Filter{Name: "stage.entered", Record: low.ID}, 0, 20)
	if err != nil || len(ev) != 2 || ev[1].Actor != string(session.Key.Subject) {
		t.Fatal(ev, err)
	}
	if err = a.Grant(ctx, session.Key.Subject, []string{"admin"}); err != nil {
		t.Fatal(err)
	}
	if _, err = u.Get(ctx, low.ID); !errors.Is(err, flow.ErrMissing) {
		t.Fatal(err)
	}
	if err = a.Grant(ctx, session.Key.Subject, []string{"manager"}); err != nil {
		t.Fatal(err)
	}
	if _, err = u.Get(ctx, low.ID); err != nil {
		t.Fatal(err)
	}
	if err = a.Revoke(ctx, issuer.Key.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = u.Get(ctx, low.ID); !errors.Is(err, flow.ErrKey) {
		t.Fatal(err)
	}
	for _, bad := range []string{"", issuer.Secret, "unknown"} {
		if _, err = a.WithKey(bad).Get(ctx, low.ID); !errors.Is(err, flow.ErrKey) {
			t.Fatal(err)
		}
	}
	admin, err := a.Login(ctx, flow.Login{External: "root", Assign: []string{"admin"}, TTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.WithKey(admin.Secret).Archive(ctx, low.ID, 2); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Exec(ctx, "UPDATE flow.keys SET expires=now() WHERE id=$1", admin.Key.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = a.WithKey(admin.Secret).Restore(ctx, low.ID, 3); !errors.Is(err, flow.ErrKey) {
		t.Fatal(err)
	}
}

func TestActorScope(t *testing.T) {
	a, c := setup(t)
	ctx := t.Context()
	d, err := config.Load("../../examples/sales/parallel.yaml")
	if err != nil {
		t.Fatal(err)
	}
	d.Roles = map[string]schema.Role{"owner": {Boards: map[string]schema.Grant{"sales": {Allow: []string{"view", "edit"}, Where: "record.name == actor.id"}}, Records: map[string]schema.Columns{"lead": {View: []string{"name"}, Edit: []string{"name", "amount"}}}}}
	if _, err = migration.Run(ctx, c, d, true); err != nil {
		t.Fatal(err)
	}
	login, err := a.Login(ctx, flow.Login{External: "a", Assign: []string{"owner"}})
	if err != nil {
		t.Fatal(err)
	}
	u := a.WithKey(login.Secret)
	for _, name := range []string{"someone", string(login.Key.Subject)} {
		rec, err := a.Records("sales").Create(ctx, flow.Create{Fields: flow.Fields{"name": name}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = a.Records("review").Attach(ctx, rec.ID, flow.Attach{Version: 1, Stage: "incoming"}); err != nil {
			t.Fatal(err)
		}
		if name == "someone" {
			if _, err = u.Get(ctx, rec.ID); !errors.Is(err, flow.ErrMissing) {
				t.Fatal(err)
			}
		} else {
			got, err := u.Get(ctx, rec.ID)
			if err != nil || len(got.Placements) != 1 || got.Placements[0].Board != "sales" {
				t.Fatal(got, err)
			}
			if _, err = u.Edit(ctx, rec.ID, flow.Edit{Version: 2, Fields: flow.Fields{"name": "someone"}}); !errors.Is(err, flow.ErrDenied) {
				t.Fatal(err)
			}
			if _, err = u.Edit(ctx, rec.ID, flow.Edit{Version: 2, Fields: flow.Fields{"amount": 3}}); err != nil {
				t.Fatal(err)
			}
		}
	}
	list, err := u.Records("sales").Query().Limit(1).Get(ctx)
	if err != nil || len(list) != 1 || list[0].Fields["name"] != string(login.Key.Subject) {
		t.Fatal(list, err)
	}
}

func TestSessionEvents(t *testing.T) {
	a, _ := access(t)
	ctx := t.Context()
	login, err := a.Login(ctx, flow.Login{External: "m", Assign: []string{"manager"}})
	if err != nil {
		t.Fatal(err)
	}
	u := a.WithKey(login.Secret)
	for _, amount := range []int{2000, 10} {
		rec, err := a.Records("sales").Create(ctx, flow.Create{Fields: flow.Fields{"name": "lead", "amount": amount}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = a.Edit(ctx, rec.ID, flow.Edit{Version: 1, Fields: flow.Fields{"name": "edited", "verified": true}}); err != nil {
			t.Fatal(err)
		}
	}
	page, err := u.Events(ctx, flow.Filter{Name: "field.*"}, 0, 1)
	if err != nil || len(page) != 1 || len(page[0].Payload) != 1 || page[0].Payload["field"] != "name" {
		t.Fatal(page, err)
	}
	if rest, err := u.Events(ctx, flow.Filter{Name: "field.*"}, page[0].Cursor, 1); err != nil || len(rest) != 0 {
		t.Fatal(rest, err)
	}
	zero := flow.Cursor(0)
	calls := 0
	sub, err := u.Subscribe(ctx, flow.Subscribe{Consumer: "test", After: &zero, Filter: flow.Filter{Name: "stage.*"}, Attempts: 2}, func(_ context.Context, e flow.Event) error {
		calls++
		if len(e.Payload) != 0 {
			t.Error("exposed change data")
		}
		if err := a.Revoke(ctx, login.Key.ID); err != nil {
			t.Error(err)
		}
		return errors.New("retry")
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = sub.Wait(); !errors.Is(err, flow.ErrKey) || calls != 1 {
		t.Fatal(calls, err)
	}
	if _, err = u.Events(ctx, flow.Filter{Name: "*"}, 0, 1); !errors.Is(err, flow.ErrKey) {
		t.Fatal(err)
	}
}

func TestBoardScope(t *testing.T) {
	a, c := access(t)
	ctx := t.Context()
	d, err := config.Load("../../examples/sales/parallel.yaml")
	if err != nil {
		t.Fatal(err)
	}
	d.Roles = map[string]schema.Role{
		"basic":   {Boards: map[string]schema.Grant{"sales": {Allow: []string{"view"}}}, Records: map[string]schema.Columns{"lead": {View: []string{"name"}}}},
		"auditor": {Boards: map[string]schema.Grant{"review": {Allow: []string{"view", "edit"}}}, Records: map[string]schema.Columns{"lead": {View: []string{"amount"}, Edit: []string{"amount"}}}},
	}
	if _, err = migration.Run(ctx, c, d, true); err != nil {
		t.Fatal(err)
	}
	login, err := a.Login(ctx, flow.Login{External: "team", Assign: []string{"basic", "auditor"}})
	if err != nil {
		t.Fatal(err)
	}
	u := a.WithKey(login.Secret)
	cat, err := u.Catalog(ctx)
	if err != nil || cat.Admin || cat.Events || len(cat.Boards) != 2 || len(cat.Boards["sales"].View) != 1 || len(cat.Boards["sales"].Edit) != 0 {
		t.Fatal(cat, err)
	}
	r, err := a.Records("sales").Create(ctx, flow.Create{Fields: flow.Fields{"name": "A"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.Records("review").Attach(ctx, r.ID, flow.Attach{Version: 1, Stage: "incoming"}); err != nil {
		t.Fatal(err)
	}
	got, err := u.Records("sales").Get(ctx, r.ID)
	if err != nil || len(got.Fields) != 1 || got.Fields["name"] != "A" || len(got.Placements) != 1 {
		t.Fatal(got, err)
	}
	in := flow.Edit{Version: 2, Fields: flow.Fields{"amount": 50}}
	if _, err = u.Records("sales").Edit(ctx, r.ID, in); !errors.Is(err, flow.ErrDenied) {
		t.Fatal(err)
	}
	got, err = u.Records("review").Edit(ctx, r.ID, in)
	if err != nil || len(got.Fields) != 1 || got.Fields["name"] != nil {
		t.Fatal(got, err)
	}
}
