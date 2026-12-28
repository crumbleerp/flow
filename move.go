package flow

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
	Version int64
	Stage   string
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
		board, ok := s.def.Boards[r.board]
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
		if !ok {
			return ErrMissing
		}
		from, to := stage(board, p.Stage), stage(board, input.Stage)
		if !slices.Contains(from.To, to.ID) || to.From != nil && !slices.Contains(to.From, from.ID) {
			return ErrTransition
		}
		values := to.When.Enter.Set
		if err = s.write(ctx, current, values); err != nil {
			return err
		}
		_, err = s.Exec(ctx, `UPDATE flow.placements SET stage=$2,position=(
   SELECT coalesce(max(position),0)+1 FROM flow.placements WHERE board=$3 AND stage=$2 AND completed IS NULL
  ) WHERE id=$1`, p.ID, to.ID, r.board)
		if err != nil {
			return err
		}
		result, err = s.bump(ctx, id)
		if err != nil {
			return err
		}
		after, _ := placement(result, r.board)
		return s.log(ctx, result, change{id, p, after, values}, "stage.exited", "placement.moved", "stage.entered")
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
	if current != version {
		return Record{}, ErrConflict
	}
	return s.get(ctx, id)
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
