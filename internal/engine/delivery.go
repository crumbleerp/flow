package engine

import (
	"context"
	"errors"

	"github.com/crumbleerp/flow/event"
	"github.com/jackc/pgx/v5"
)

func (s session) streamAccess(f event.Filter) error {
	if s.access == nil || f.Board == "" && len(s.chat) > 0 {
		return nil
	}
	for board, rules := range s.access {
		if f.Board != "" && board != f.Board {
			continue
		}
		var view, events bool
		for _, r := range rules {
			view = view || permits(r.Allow, "view")
			events = events || permits(r.Allow, "events")
		}
		if view && events {
			return nil
		}
	}
	return ErrDenied
}

// A full operation payload may contain unrelated fields or portal branches.
// Restricted listeners receive only the envelope and visible changed field key.
func (s session) visibleEvent(ctx context.Context, e *event.Event) (bool, error) {
	if s.access == nil {
		return true, nil
	}
	if e.Comment != "" || e.Attachment != "" {
		kind, _ := e.Payload["scope"].(string)
		id, _ := e.Payload["target"].(string)
		_, _, err := s.owner(ctx, Scope{kind, id}, true)
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, ErrDenied) || errors.Is(err, ErrMissing) {
			return false, nil
		}
		return err == nil, err
	}
	if e.Record == "" {
		return false, nil
	}
	if e.Relation != "" {
		target, _ := e.Payload["target"].(string)
		for _, id := range []ID{e.Record, ID(target)} {
			if _, err := s.endpoint(ctx, id, "events"); err != nil {
				if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, ErrMissing) || errors.Is(err, ErrDenied) {
					return false, nil
				}
				return false, err
			}
		}
		return true, nil
	}
	rec, err := s.get(ctx, e.Record)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, pl := range rec.Placements {
		if e.Board != "" && pl.Board != e.Board || !s.access.allows(pl.Board, "events", rec.Fields) || !s.access.allows(pl.Board, "view", rec.Fields) {
			continue
		}
		payload := map[string]any{}
		if e.Name == "field.changed" {
			key, ok := e.Payload["field"].(string)
			if !ok {
				return false, nil
			}
			readable := false
			for _, r := range s.access[pl.Board] {
				if permits(r.Allow, "view") && permits(r.View, key) && r.matches(rec.Fields) {
					readable = true
					break
				}
			}
			if !readable {
				continue
			}
			payload["field"] = key
		}
		e.Payload = payload
		return true, nil
	}
	return false, nil
}

func (a *App) replay(ctx context.Context, f event.Filter, after event.Cursor, limit int) ([]event.Event, error) {
	if limit == 0 {
		limit = 100
	}
	out := []event.Event{}
	err := a.run(ctx, func(s session) error {
		if err := s.streamAccess(f); err != nil {
			return err
		}
		var tail event.Cursor
		if err := s.QueryRow(ctx, "SELECT cursor FROM flow.stream").Scan(&tail); err != nil {
			return err
		}
		batch := limit
		for {
			page, err := readEvents(ctx, s, f, after, batch)
			if err != nil {
				return err
			}
			allowed, err := s.eventEndpoints(ctx, page)
			if err != nil {
				return err
			}
			for _, e := range page {
				if e.Cursor > tail {
					return nil
				}
				var ok bool
				if e.Relation != "" && s.access != nil {
					target, _ := e.Payload["target"].(string)
					ok = allowed[e.Record] && allowed[ID(target)]
				} else {
					ok, err = s.visibleEvent(ctx, &e)
				}
				if err != nil {
					return err
				}
				if ok {
					out = append(out, e)
				}
				if len(out) == limit {
					return nil
				}
				after = e.Cursor
			}
			if len(page) < batch || after >= tail {
				return nil
			}
			// A small limit may still require skipping many hidden rows.
			batch = max(100, batch)
		}
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (a *App) listener(ctx context.Context, o *event.Options, handler event.Handler) (event.Handler, error) {
	err := a.run(ctx, func(s session) error {
		if o.Consumer != "" {
			var key string
			if err := s.QueryRow(ctx, "SELECT id::text FROM flow.keys WHERE digest=$1", a.digest).Scan(&key); err != nil {
				return err
			}
			o.Consumer = key + ":" + o.Consumer
		}
		return s.streamAccess(o.Filter)
	})
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, e event.Event) error {
		var ok bool
		err := a.run(ctx, func(s session) error {
			if err := s.streamAccess(o.Filter); err != nil {
				return err
			}
			var err error
			ok, err = s.visibleEvent(ctx, &e)
			return err
		})
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		return handler(ctx, e)
	}, nil
}
