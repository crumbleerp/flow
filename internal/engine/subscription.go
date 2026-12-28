package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/crumbleerp/flow/event"
	"github.com/crumbleerp/flow/internal/migration"
	"github.com/jackc/pgx/v5"
)

var (
	ErrConsumerBusy   = errors.New("consumer already running")
	ErrConsumerFilter = errors.New("consumer filter differs from its saved filter")
)

type listeners struct {
	sync.Mutex
	closed bool
	active map[*Subscription]struct{}
}

type Subscription struct {
	cancel context.CancelFunc
	done   chan struct{}
	err    error
}

func (s *Subscription) Wait() error  { <-s.done; return s.err }
func (s *Subscription) Close() error { s.cancel(); return s.Wait() }

func (a *App) Close() {
	if a.digest != nil {
		return
	}
	a.listeners.Lock()
	a.listeners.closed = true
	var active []*Subscription
	for sub := range a.listeners.active {
		active = append(active, sub)
		sub.cancel()
	}
	a.listeners.Unlock()
	for _, sub := range active {
		_ = sub.Wait()
	}
	a.pool.Close()
}

// On follows new matching events until cancellation or a terminal error.
func (a *App) On(ctx context.Context, name string, handler event.Handler) (*Subscription, error) {
	return a.Subscribe(ctx, event.Options{Filter: event.Filter{Name: name}}, handler)
}

// Subscribe registers before returning. Each subscription owns one PostgreSQL
// session outside the application pool so handlers may safely call back into Flow.
func (a *App) Subscribe(ctx context.Context, opts event.Options, handler event.Handler) (*Subscription, error) {
	if handler == nil {
		return nil, errors.New("event handler required")
	}
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	if a.digest != nil {
		var err error
		handler, err = a.listener(ctx, &opts, handler)
		if err != nil {
			return nil, err
		}
	}
	if opts.Attempts == 0 {
		opts.Attempts = 4
	}
	ctx, cancel := context.WithCancel(ctx)
	sub := &Subscription{done: make(chan struct{}), cancel: cancel}
	a.listeners.Lock()
	if a.listeners.closed {
		a.listeners.Unlock()
		cancel()
		return nil, errors.New("flow is closed")
	}
	a.listeners.active[sub] = struct{}{}
	a.listeners.Unlock()
	finish := func(err error) {
		cancel()
		sub.err = err
		a.listeners.Lock()
		delete(a.listeners.active, sub)
		close(sub.done)
		a.listeners.Unlock()
	}
	conn, err := pgx.ConnectConfig(ctx, a.pool.Config().ConnConfig.Copy())
	if err != nil {
		finish(err)
		return nil, err
	}
	after, err := register(ctx, conn, opts)
	if err != nil {
		conn.Close(context.Background())
		finish(err)
		return nil, err
	}
	go func() {
		err := a.follow(ctx, conn, opts, after, handler)
		conn.Close(context.Background())
		if ctx.Err() != nil {
			err = nil
		}
		finish(err)
	}()
	return sub, nil
}

func register(ctx context.Context, c *pgx.Conn, o event.Options) (event.Cursor, error) {
	if _, err := c.Exec(ctx, "LISTEN flow_events"); err != nil {
		return 0, err
	}
	var version int
	if err := c.QueryRow(ctx, "SELECT max(version) FROM flow.migrations").Scan(&version); err != nil {
		return 0, err
	}
	if version != migration.Version {
		return 0, ErrMigration
	}
	// LISTEN is committed before sampling the tail. Notifications are hints only.
	var tail event.Cursor
	if err := c.QueryRow(ctx, "SELECT cursor FROM flow.stream").Scan(&tail); err != nil {
		return 0, err
	}
	if o.After != nil {
		if *o.After > tail {
			return 0, errors.New("cursor exceeds current event tail")
		}
		tail = *o.After
	}
	if o.Consumer == "" {
		return tail, nil
	}
	var locked bool
	if err := c.QueryRow(ctx, "SELECT pg_try_advisory_lock(3,hashtext($1))", o.Consumer).Scan(&locked); err != nil {
		return 0, err
	}
	if !locked {
		return 0, ErrConsumerBusy
	}
	if _, err := c.Exec(ctx, `INSERT INTO flow.subscriptions(name,filter,cursor) VALUES($1,$2,$3)
 ON CONFLICT(name) DO NOTHING`, o.Consumer, o.Filter, tail); err != nil {
		return 0, err
	}
	var same bool
	if err := c.QueryRow(ctx, "SELECT cursor,filter=$2::jsonb FROM flow.subscriptions WHERE name=$1", o.Consumer, o.Filter).Scan(&tail, &same); err != nil {
		return 0, err
	}
	if !same {
		return 0, ErrConsumerFilter
	}
	return tail, nil
}

func (a *App) follow(ctx context.Context, c *pgx.Conn, o event.Options, after event.Cursor, handler event.Handler) error {
	scanned := after
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		// Sample before scanning. A newer commit will either be in the page or
		// observed on the next pass. Do not rescan a long nonmatching suffix.
		var tail event.Cursor
		if err := c.QueryRow(ctx, "SELECT cursor FROM flow.stream").Scan(&tail); err != nil {
			return err
		}
		page, err := readEvents(ctx, c, o.Filter, scanned, 64)
		if err != nil {
			return err
		}
		if len(page) == 0 {
			if a.digest != nil {
				if err := a.run(ctx, func(s session) error { return s.streamAccess(o.Filter) }); err != nil {
					return err
				}
			}
			scanned = tail
			wait, cancel := context.WithTimeout(ctx, 5*time.Second)
			_, err = c.WaitForNotification(wait)
			cancel()
			if err != nil && !errors.Is(err, context.DeadlineExceeded) {
				return err
			}
			continue
		}
		for _, e := range page {
			if err = deliver(ctx, e, o.Attempts, handler); err != nil {
				return err
			}
			if o.Consumer != "" {
				tag, err := c.Exec(ctx, "UPDATE flow.subscriptions SET cursor=$2,updated=clock_timestamp() WHERE name=$1 AND cursor=$3", o.Consumer, e.Cursor, after)
				if err != nil {
					return err
				}
				if tag.RowsAffected() != 1 {
					return ErrConflict
				}
			}
			after = e.Cursor
			scanned = after
		}
	}
}

func deliver(ctx context.Context, e event.Event, attempts int, handler event.Handler) error {
	var original []byte
	if attempts > 1 {
		var err error
		original, err = json.Marshal(e.Payload)
		if err != nil {
			return err
		}
	}
	delay := 100 * time.Millisecond
	for i := 1; ; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if i > 1 {
			e.Payload = nil
			if err := decode(original, &e.Payload); err != nil {
				return err
			}
		}
		err := handler(ctx, e)
		if err == nil {
			return nil
		}
		if i == attempts {
			return fmt.Errorf("event %s after %d attempts: %w", e.ID, i, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		delay = min(delay*2, 5*time.Second)
	}
}
