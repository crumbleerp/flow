package engine

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/crumbleerp/flow/schema"
	"github.com/jackc/pgx/v5"
)

type Move struct {
	Version  int64
	Stage    string
	Position Position
}

var ErrTransition = errors.New("transition denied")

func stage(b schema.Board, id string) schema.Stage {
	for _, st := range b.Stages {
		if st.ID == id {
			return st
		}
	}
	return schema.Stage{}
}
func placement(r Record, board string) (Placement, bool) {
	for _, p := range r.Placements {
		if p.Board == board {
			return p, true
		}
	}
	return Placement{}, false
}

type change struct {
	Record ID        `json:"record"`
	Before Placement `json:"before"`
	After  Placement `json:"after"`
	Fields Fields    `json:"fields,omitempty"`
}

func (r Records) Move(ctx context.Context, id ID, input Move) (Record, error) {
	var result Record
	err := r.app.run(ctx, func(s session) error {
		_, ok := s.def.Boards[r.board]
		if !ok {
			return ErrBoard
		}
		if err := s.lockBoard(ctx, r.board); err != nil {
			return err
		}
		current, err := s.lock(ctx, id, input.Version)
		if err != nil {
			return err
		}
		p, ok := placement(current, r.board)
		if !ok || !s.access.allows(r.board, "view", current.Fields) {
			return ErrMissing
		}
		if err = s.access.write(r.board, "move", current.Fields, nil, nil); err != nil {
			return err
		}
		if err = s.anchor(ctx, r.board, input.Position); err != nil {
			return err
		}
		target := input.Stage
		if target == "" {
			target = p.Stage
		}
		step, err := s.shift(ctx, current, p, target, input.Position)
		if err != nil {
			return err
		}
		if step == nil {
			result, err = r.project(s.access, current)
			return err
		}
		if target != p.Stage {
			if err = s.arrive(ctx, id, r.board, stage(s.def.Boards[r.board], target)); err != nil {
				return err
			}
		}
		result, err = s.bump(ctx, id)
		if err != nil {
			return err
		}
		if err = s.access.write(r.board, "move", current.Fields, result.Fields, nil); err != nil {
			return err
		}
		if err = s.log(ctx, result, step); err != nil {
			return err
		}
		// Keep active placements for unscoped reads. A portal worker may have
		// completed their only visible placement, so return that exact run once.
		if active, ok := placement(result, r.board); !ok || active.ID != p.ID {
			if !r.scoped {
				projected, err := r.project(s.access, result)
				if !errors.Is(err, ErrMissing) {
					result = projected
					return err
				}
			}
			p.Review = nil
			if err = s.QueryRow(ctx, "SELECT stage,position::text FROM flow.placements WHERE id=$1 AND completed IS NOT NULL", p.ID).Scan(&p.Stage, &p.Position); err != nil {
				return err
			}
			result.Placements = []Placement{p}
		}
		result, err = r.project(s.access, result)
		return err
	})
	if err != nil {
		return Record{}, err
	}
	return result, nil
}

func (s session) lock(ctx context.Context, id ID, version int64) (Record, error) {
	var current int64
	if err := s.QueryRow(ctx, "SELECT version FROM flow.records WHERE id=$1 AND archived IS NULL AND deleted IS NULL FOR UPDATE", id).Scan(&current); err != nil {
		return Record{}, err
	}
	rec, err := s.get(ctx, id)
	if err != nil {
		return Record{}, err
	}
	if _, err = s.access.project(rec); err != nil {
		return Record{}, err
	}
	if current != version {
		return Record{}, ErrConflict
	}
	s.run.before = rec.Fields
	return rec, err
}

func (s session) bump(ctx context.Context, id ID) (Record, error) {
	if _, err := s.Exec(ctx, "UPDATE flow.records SET version=version+1,updated=clock_timestamp() WHERE id=$1", id); err != nil {
		return Record{}, err
	}
	return s.get(ctx, id)
}

func (s session) write(ctx context.Context, r Record, values Fields) error {
	if len(values) == 0 {
		return nil
	}
	table := pgx.Identifier{"data", r.Schema}.Sanitize()
	var pairs []string
	for _, k := range slices.Sorted(maps.Keys(values)) {
		col := pgx.Identifier{k}.Sanitize()
		pairs = append(pairs, col+"=v."+col)
	}
	_, err := s.Exec(ctx, "UPDATE "+table+" AS d SET "+strings.Join(pairs, ",")+" FROM jsonb_populate_record(NULL::"+table+",$1) AS v WHERE d.id=$2", values, r.ID)
	return err
}

var ErrGuard = errors.New("stage guard rejected record")

func (s session) guard(key string, target schema.Stage, fields Fields, creating bool) error {
	ok, err := s.def.Schemas[key].Allows(target, fields, creating)
	if err != nil {
		return err
	}
	if !ok {
		return ErrGuard
	}
	return nil
}

func (s session) shift(ctx context.Context, current Record, p Placement, target string, pos Position) (*change, error) {
	id := current.ID
	board := s.def.Boards[p.Board]
	var err error
	var values Fields

	if target != p.Stage {
		from, to := stage(board, p.Stage), stage(board, target)
		if !slices.Contains(from.To, to.ID) || to.From != nil && !slices.Contains(to.From, from.ID) {
			return nil, ErrTransition
		}
		if err := s.leave(ctx, p, from.Portals); err != nil {
			return nil, err
		}
		if err := s.guard(board.Schema, to, current.Fields, false); err != nil {
			return nil, err
		}
		values, err = s.effects(ctx, current, p.Stage, false, from.When.Exit, &to.When.Enter)
		if err != nil {
			return nil, err
		}
	}
	rank, unchanged, err := s.rank(ctx, p, target, pos)
	if err != nil {
		return nil, err
	}
	if unchanged {
		return nil, nil
	}
	if err = s.write(ctx, current, values); err != nil {
		return nil, err
	}
	if _, err = s.Exec(ctx, "UPDATE flow.placements SET stage=$2,position=$3::text::numeric WHERE id=$1", p.ID, target, rank); err != nil {
		return nil, err
	}

	after := p
	after.Stage, after.Position = target, rank
	if target != p.Stage {
		after.Review = nil
		from, to := stage(board, p.Stage), stage(board, target)
		s.emit(p, "", "stage.exited")
		if from.When.Exit != nil {
			s.emit(p, "", from.When.Exit.Emit...)
		}
		s.emit(after, "", "placement.moved", "stage.entered")
		s.emit(after, "", to.When.Enter.Emit...)
	} else {
		s.emit(p, "", "placement.reordered")
	}
	return &change{id, p, after, values}, nil
}
