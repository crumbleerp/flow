package engine_test

import (
	"errors"
	"testing"

	"github.com/crumbleerp/flow"
	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/internal/migration"
	"github.com/crumbleerp/flow/schema"
)

func TestDiscussion(t *testing.T) {
	a, c := setup(t)
	ctx := t.Context()
	d, err := config.Load("../../examples/sales/discussion.yaml")
	if err != nil {
		t.Fatal(err)
	}
	d.Services["team"] = schema.Service{Roles: []string{"reviewer"}, Default: "reviewer"}
	if _, err = migration.Run(ctx, c, d, true); err != nil {
		t.Fatal(err)
	}
	issuer, err := a.CreateIssuer(ctx, flow.Issuer{Name: "team", Service: "team", Delegate: []string{"reviewer"}})
	if err != nil {
		t.Fatal(err)
	}
	key, err := a.WithKey(issuer.Secret).Login(ctx, flow.Login{External: "member"})
	if err != nil {
		t.Fatal(err)
	}
	u := a.WithKey(key.Secret)
	other, err := a.Login(ctx, flow.Login{External: "other", Assign: []string{"reviewer"}})
	if err != nil {
		t.Fatal(err)
	}
	v := a.WithKey(other.Secret)
	r, err := a.Get(ctx, lead(t, a, "", 20))
	if err != nil {
		t.Fatal(err)
	}
	parts := []flow.Part{{Type: "mention", Identity: key.Key.Subject}, {Type: "text", Text: "Review"}}
	for _, scope := range []flow.Scope{{Type: "instance"}, {Type: "service", ID: "team"}, {Type: "record", ID: string(r.ID)}, {Type: "placement", ID: string(r.Placements[0].ID)}} {
		root, err := u.Post(ctx, flow.Post{Scope: scope, Content: parts})
		if err != nil {
			t.Fatal(scope, err)
		}
		if scope.Type == "service" {
			if _, err = v.Comments(ctx, flow.Comments{Parent: root.ID}); !errors.Is(err, flow.ErrMissing) {
				t.Fatal(err)
			}
		}
		if _, err = v.EditComment(ctx, root.ID, 1, parts); err == nil {
			t.Fatal("foreign edit")
		}
		reply, err := u.Post(ctx, flow.Post{Parent: root.ID, Content: parts})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = u.Post(ctx, flow.Post{Scope: scope, Parent: root.ID, Content: parts}); !errors.Is(err, flow.ErrComment) {
			t.Fatal(err)
		}
		for range 2 {
			x, err := u.React(ctx, reply.ID, "👍", true)
			if err != nil || len(x.Reactions) != 1 || !x.Reactions[0].Mine || x.Reactions[0].Count != 1 {
				t.Fatal(x, err)
			}
		}
		if _, err = u.Resolve(ctx, root.ID, true); err != nil {
			t.Fatal(err)
		}
		if _, err = u.Post(ctx, flow.Post{Parent: reply.ID, Content: parts}); !errors.Is(err, flow.ErrResolved) {
			t.Fatal(err)
		}
		if _, err = u.Resolve(ctx, root.ID, false); err != nil {
			t.Fatal(err)
		}
		if _, err = u.Pin(ctx, root.ID, true); err != nil {
			t.Fatal(err)
		}
		leaf, err := u.Post(ctx, flow.Post{Parent: reply.ID, Content: parts})
		if err != nil || leaf.Root != root.ID {
			t.Fatal(leaf, err)
		}
		if _, err = u.EditComment(ctx, reply.ID, 1, parts); err != nil {
			t.Fatal(err)
		}
		if _, err = u.DeleteComment(ctx, reply.ID, 1); !errors.Is(err, flow.ErrConflict) {
			t.Fatal(err)
		}
		if _, err = u.DeleteComment(ctx, reply.ID, 2); err != nil {
			t.Fatal(err)
		}
		rows, err := u.Comments(ctx, flow.Comments{Parent: root.ID})
		if err != nil || len(rows) != 1 || !rows[0].Deleted || len(rows[0].Content) != 0 || len(rows[0].Reactions) != 0 || rows[0].Replies != 1 {
			t.Fatal(rows, err)
		}
		roots, err := u.Comments(ctx, flow.Comments{Scope: scope})
		if err != nil || len(roots) != 1 || !roots[0].Pinned || roots[0].Replies != 1 {
			t.Fatal(roots, err)
		}
	}
	for _, tt := range []struct {
		app  *flow.App
		want int
	}{{u, 12}, {v, 9}} {
		ev, err := tt.app.Events(ctx, flow.Filter{Name: "comment.created"}, 0, 100)
		if err != nil || len(ev) != tt.want {
			t.Fatal(len(ev), err)
		}
	}
	ev, err := u.Events(ctx, flow.Filter{Name: "comment.reacted", Record: r.ID}, 0, 100)
	if err != nil || len(ev) != 2 {
		t.Fatal(ev, err)
	}
	if _, err = a.Archive(ctx, r.ID, r.Version); err != nil {
		t.Fatal(err)
	}
	ev, err = u.Events(ctx, flow.Filter{Name: "comment.*", Record: r.ID}, 0, 100)
	if err != nil || len(ev) != 0 {
		t.Fatal(ev, err)
	}
}
