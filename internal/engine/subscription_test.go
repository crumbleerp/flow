package engine_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/crumbleerp/flow"
	"github.com/crumbleerp/flow/internal/testdb"
)

func receive(t *testing.T, ch <-chan flow.Event) flow.Event {
	t.Helper()
	select {
	case e := <-ch:
		return e
	case <-time.After(4 * time.Second):
		t.Fatal("event not received")
		return flow.Event{}
	}
}

func TestIndependentSubscriptions(t *testing.T) {
	app, c := setup(t)
	ctx := t.Context()
	sales := app.Records("sales")
	create := func() flow.Record {
		r, err := sales.Create(ctx, flow.Create{Fields: flow.Fields{"name": "A"}})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	create()
	good := make(chan flow.Event, 8)
	bad := make(chan flow.Event, 8)
	stop := errors.New("consumer failed")
	opts := flow.Subscribe{Consumer: "notifications", Filter: flow.Filter{Name: "record.created"}, Attempts: 2}
	failed, err := app.Subscribe(ctx, opts, func(_ context.Context, e flow.Event) error { bad <- e; return stop })
	if err != nil {
		t.Fatal(err)
	}
	handle := func(_ context.Context, e flow.Event) error { good <- e; return nil }
	if _, err = app.Subscribe(ctx, opts, handle); !errors.Is(err, flow.ErrConsumerBusy) {
		t.Fatal(err)
	}
	live, err := app.On(ctx, "record.*", handle)
	if err != nil {
		t.Fatal(err)
	}
	first, second := create(), create()
	retry := receive(t, bad)
	if retry.Record != first.ID || receive(t, bad).ID != retry.ID {
		t.Fatal(retry)
	}
	if receive(t, good).ID != retry.ID || receive(t, good).Record != second.ID {
		t.Fatal("unexpected fanout")
	}
	if err = failed.Wait(); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	if err = live.Close(); err != nil {
		t.Fatal(err)
	}
	different := opts
	different.Filter.Name = "*"
	if _, err = app.Subscribe(ctx, different, handle); !errors.Is(err, flow.ErrConsumerFilter) {
		t.Fatal(err)
	}
	// A fresh host resumes at the unacknowledged event.
	other, err := flow.Open(ctx, testdb.URL(c))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	opts.Attempts = 1
	resumed, err := other.Subscribe(ctx, opts, func(_ context.Context, e flow.Event) error {
		good <- e
		if e.Record == second.ID {
			return stop
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if receive(t, good).ID != retry.ID || receive(t, good).Record != second.ID {
		t.Fatal("resume order")
	}
	if err = resumed.Wait(); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	again, err := app.Subscribe(ctx, opts, handle)
	if err != nil {
		t.Fatal(err)
	}
	if receive(t, good).Record != second.ID {
		t.Fatal("acknowledged first event replayed")
	}
	if err = again.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestReplayThenLive(t *testing.T) {
	app, _ := workflow(t, "actions", nil)
	ctx := t.Context()
	tasks := app.Records("tasks")
	r, err := tasks.Create(ctx, flow.Create{})
	if err != nil {
		t.Fatal(err)
	}
	events := make(chan flow.Event, 8)
	zero := flow.Cursor(0)
	sub, err := app.Subscribe(ctx, flow.Subscribe{After: &zero, Filter: flow.Filter{Name: "stage.entered", Board: "tasks"}}, func(ctx context.Context, e flow.Event) error {
		if _, err := app.Get(ctx, e.Record); err != nil {
			return err
		}
		events <- e
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	move(t, app, r, "tasks", "processing")
	if receive(t, events).Stage != "queue" || receive(t, events).Stage != "processing" {
		t.Fatal("gap between replay and live")
	}
	app.Close()
	if err = sub.Wait(); err != nil {
		t.Fatal(err)
	}
	if _, err = app.On(ctx, "*", nil); err == nil {
		t.Fatal("nil handler accepted")
	}
}

func TestCancellationAndRetry(t *testing.T) {
	app, _ := setup(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	seen := make(chan flow.Event, 4)
	sub, err := app.On(ctx, "record.created", func(ctx context.Context, e flow.Event) error {
		if e.Payload["id"] == nil {
			return errors.New("payload changed on retry")
		}
		delete(e.Payload, "id")
		seen <- e
		return errors.New("retry")
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = app.Records("sales").Create(ctx, flow.Create{Fields: flow.Fields{"name": "A"}}); err != nil {
		t.Fatal(err)
	}
	first := receive(t, seen)
	if second := receive(t, seen); second.ID != first.ID {
		t.Fatal(second)
	}
	cancel()
	if err = sub.Wait(); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidSubscription(t *testing.T) {
	app, _ := setup(t)
	future := flow.Cursor(999)
	for _, o := range []flow.Subscribe{
		{Filter: flow.Filter{Name: "*"}, After: &future},
		{Filter: flow.Filter{Name: "*", Record: "bad"}},
		{Filter: flow.Filter{Name: "record.*"}, Consumer: "bad name"},
		{Filter: flow.Filter{Name: "record.*"}, Attempts: -1},
	} {
		if _, err := app.Subscribe(t.Context(), o, func(context.Context, flow.Event) error { return nil }); err == nil {
			t.Fatal(o)
		}
	}
}
