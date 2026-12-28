package engine

import (
	"context"
	"errors"

	"github.com/crumbleerp/flow/schema"
)

type automatic struct{ board, from, to string }

// Drain moves only after the entire portal group has been initialized.
// This keeps a reused nested result from completing a half-built group.
func (s session) arrive(ctx context.Context, id ID, board string, st schema.Stage) error {
	if err := s.enter(ctx, id, board, st); err != nil {
		return err
	}
	for i := 0; i < len(s.run.moves); i++ {
		s.run.count++
		if s.run.count > 128 {
			return errors.New("workflow command limit exceeded")
		}
		m := s.run.moves[i]
		rec, err := s.get(ctx, id)
		if err != nil {
			return err
		}
		p, ok := placement(rec, m.board)
		if !ok || p.Stage != m.from {
			return ErrState
		}
		step, events, err := s.shift(ctx, rec, p, m.to, Position{})
		if err != nil {
			return err
		}
		s.run.events = append(s.run.events, events...)
		s.run.steps = append(s.run.steps, Fields{"move": step})
		if err = s.enter(ctx, id, m.board, stage(s.def.Boards[m.board], m.to)); err != nil {
			return err
		}
	}
	return nil
}
