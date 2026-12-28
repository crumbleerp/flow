package server

import (
	"context"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/internal/engine"
	"github.com/crumbleerp/flow/internal/migration"
	"github.com/crumbleerp/flow/internal/testdb"
)

func TestShutdownWithSubscriber(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	c := testdb.New(t)()
	defer c.Close(context.Background())
	d, err := config.Load("../../examples/sales/access.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = migration.Run(ctx, c, d, true); err != nil {
		t.Fatal(err)
	}
	a, err := engine.Open(ctx, testdb.URL(c))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	login, err := a.Login(ctx, engine.Login{External: "m", Assign: []string{"manager"}})
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- Serve(srv, listener, a) }()
	req, err := http.NewRequestWithContext(ctx, "POST", "http://"+listener.Addr().String()+"/graphql", strings.NewReader(`{"query":"subscription {events {cursor}}"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+login.Secret)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal(resp.Status)
	}
	stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("server did not terminate")
	}
}
