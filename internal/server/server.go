// Package server runs the standalone Flow HTTP listener.
package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/crumbleerp/flow/internal/engine"
	"github.com/crumbleerp/flow/internal/graphql"
)

// Serve owns listener until cancellation. BaseContext also cancels long-running
// subscriptions, which Shutdown alone would leave waiting for a new event.
func Serve(ctx context.Context, listener net.Listener, app *engine.App) error {
	mux := http.NewServeMux()
	mux.Handle("/graphql", graphql.New(app))
	base, cancel := context.WithCancel(ctx)
	defer cancel()
	srv := http.Server{Handler: mux, BaseContext: func(net.Listener) context.Context { return base },
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, WriteTimeout: 30 * time.Second}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	select {
	case err := <-done:
		_ = srv.Close()
		return err
	case <-ctx.Done():
		stop, release := context.WithTimeout(context.Background(), 5*time.Second)
		defer release()
		if err := srv.Shutdown(stop); err != nil {
			_ = srv.Close()
			return err
		}
		if err := <-done; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
