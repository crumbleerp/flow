package engine_test

import (
	"errors"
	"testing"
	"time"

	"github.com/crumbleerp/flow"
	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/internal/migration"
	"github.com/jackc/pgx/v5"
)

func access(t *testing.T) (*flow.App, *pgx.Conn) {
	t.Helper()
	a, c := setup(t)
	d, err := config.Load("../../examples/sales/access.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = migration.Run(t.Context(), c, d, true); err != nil {
		t.Fatal(err)
	}
	return a, c
}

func TestIdentity(t *testing.T) {
	a, c := access(t)
	ctx := t.Context()
	in := flow.Issuer{Name: "app", Service: "website", Delegate: []string{"reader", "manager"}}
	issuer, err := a.CreateIssuer(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	host := a.WithKey(issuer.Secret)
	login := flow.Login{External: "external", Profile: flow.Fields{"name": "A", "metadata": flow.Fields{"locale": "en"}}}
	first, err := host.Login(ctx, login)
	if err != nil || len(first.Key.Roles) != 1 || first.Key.Roles[0] != "reader" {
		t.Fatal(err)
	}
	id := first.Key.Subject
	for _, bad := range []flow.Login{
		{External: "external", Assign: []string{"manager"}}, {External: "external", Scope: []string{"manager"}, Profile: flow.Fields{"name": "B"}},
		{External: "external", TTL: 2 * time.Hour}, {External: "external", Scope: []string{"admin"}},
	} {
		if _, err = host.Login(ctx, bad); err == nil {
			t.Fatal("allowed invalid login")
		}
	}
	second, err := host.Login(ctx, flow.Login{External: "external", Scope: []string{}, Profile: flow.Fields{"metadata": nil}})
	if err != nil || second.Key.Subject != id || second.Secret == first.Secret || len(second.Key.Roles) != 0 {
		t.Fatal(err)
	}
	user, err := a.Identity(ctx, id)
	if err != nil || user.Profile["name"] != "A" || len(user.Profile) != 1 {
		t.Fatal(user, err)
	}
	if err = host.Grant(ctx, id, []string{"admin"}); !errors.Is(err, flow.ErrDenied) {
		t.Fatal(err)
	}
	if _, err = a.WithKey(first.Secret).Login(ctx, login); !errors.Is(err, flow.ErrKey) {
		t.Fatal(err)
	}
	rotated, err := a.Rotate(ctx, issuer.Key.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = host.Login(ctx, login); !errors.Is(err, flow.ErrKey) {
		t.Fatal(err)
	}
	if got, err := a.WithKey(rotated.Secret).Login(ctx, login); err != nil || got.Key.Subject != id {
		t.Fatal(err)
	}
	in.Assign = true
	other, err := a.CreateIssuer(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	login.Assign = []string{"manager"}
	login.Scope = []string{"manager"}
	fresh, err := a.WithKey(other.Secret).Login(ctx, login)
	if err != nil || fresh.Key.Subject == id || len(fresh.Key.Roles) != 1 {
		t.Fatal(err)
	}
	d, err := config.Load("../../examples/sales/access.yaml")
	if err != nil {
		t.Fatal(err)
	}
	delete(d.Services, "website")
	if _, err = migration.Run(ctx, c, d, true); err == nil {
		t.Fatal("removed live service")
	}
	for _, k := range []flow.Key{issuer.Key, other.Key} {
		if err = a.Revoke(ctx, k.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = migration.Run(ctx, c, d, true); err != nil {
		t.Fatal(err)
	}
}
