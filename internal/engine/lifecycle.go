package engine

import (
	"context"
	"errors"
)

type State struct {
	ID      ID     `json:"id"`
	Version int64  `json:"version"`
	Status  string `json:"status"`
}

var ErrState = errors.New("invalid lifecycle transition")

func (a *App) Archive(ctx context.Context, id ID, version int64) (State, error) {
	return a.transition(ctx, id, version, "archived")
}
func (a *App) Restore(ctx context.Context, id ID, version int64) (State, error) {
	return a.transition(ctx, id, version, "restored")
}
func (a *App) Delete(ctx context.Context, id ID, version int64) (State, error) {
	return a.transition(ctx, id, version, "deleted")
}

func (a *App) transition(ctx context.Context, id ID, version int64, event string) (State, error) {
	result := State{ID: id, Status: event}
	err := a.run(ctx, func(s session) error {
		if s.access != nil {
			return ErrDenied
		}
		// Match movement lock order for every board that owns a placement.
		var boards []string
		if err := s.QueryRow(ctx, "SELECT ARRAY(SELECT board FROM flow.placements WHERE record=$1 AND completed IS NULL ORDER BY board)", id).Scan(&boards); err != nil {
			return err
		}
		if err := s.lockBoard(ctx, boards...); err != nil {
			return err
		}
		var current int64
		var archived bool
		if err := s.QueryRow(ctx, "SELECT version,archived IS NOT NULL FROM flow.records WHERE id=$1 AND deleted IS NULL FOR UPDATE", id).Scan(&current, &archived); err != nil {
			return err
		}
		if version != current {
			return ErrConflict
		}
		if event == "restored" && !archived || event == "archived" && archived {
			return ErrState
		}
		if event == "restored" {
			result.Status = "active"
			var schema string
			var stages map[string]string
			if err := s.QueryRow(ctx, `SELECT r.schema,(SELECT jsonb_object_agg(board,stage) FROM flow.placements WHERE record=r.id AND completed IS NULL) FROM flow.records r WHERE id=$1`, id).Scan(&schema, &stages); err != nil {
				return err
			}
			for key, value := range stages {
				b := s.def.Boards[key]
				if b.Schema != schema || stage(b, value).ID == "" {
					return ErrState
				}
			}
		}
		if event == "deleted" {
			if err := s.detach(ctx, id); err != nil {
				return err
			}
			if _, err := s.Exec(ctx, "UPDATE flow.placements SET completed=now() WHERE record=$1 AND completed IS NULL", id); err != nil {
				return err
			}
		}
		if err := s.QueryRow(ctx, `UPDATE flow.records SET
   archived=CASE WHEN $2='archived' THEN now() END,
   deleted=CASE WHEN $2='deleted' THEN now() END,
   updated=clock_timestamp(),version=version+1 WHERE id=$1 RETURNING version`, id, event).Scan(&result.Version); err != nil {
			return err
		}
		return s.log(ctx, Record{ID: id, Version: result.Version}, result, "record."+event)
	})
	if err != nil {
		return State{}, err
	}
	return result, nil
}
