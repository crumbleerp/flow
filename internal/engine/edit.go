package engine

import (
	"context"
	"errors"
)

type Edit struct {
	Version int64
	Fields  Fields
}

// Edit patches the supplied fields. A nil value clears an optional field.
func (a *App) Edit(ctx context.Context, id ID, in Edit) (Record, error) {
	return Records{app: a}.edit(ctx, id, in)
}

// Edit requires permission on this board and returns its projection only.
func (r Records) Edit(ctx context.Context, id ID, in Edit) (Record, error) {
	return r.Scoped().edit(ctx, id, in)
}
func (r Records) edit(ctx context.Context, id ID, in Edit) (Record, error) {
	var result Record
	if len(in.Fields) == 0 {
		return result, errors.New("provide fields to edit")
	}
	err := r.app.run(ctx, func(s session) error {
		rec, err := s.lock(ctx, id, in.Version)
		if err != nil {
			return err
		}
		if r.scoped {
			pl, ok := placement(rec, r.board)
			if !ok || !s.access.allows(r.board, "view", rec.Fields) {
				return ErrMissing
			}
			rec.Placements = []Placement{pl}
		}
		if err = s.access.edit(rec, nil, in.Fields); err != nil {
			return err
		}
		if err = s.def.Schemas[rec.Schema].Check(in.Fields, true); err != nil {
			return err
		}
		if err = s.write(ctx, rec, in.Fields); err != nil {
			return err
		}
		result, err = s.bump(ctx, id)
		if err != nil {
			return err
		}
		old := Fields{}
		for key := range in.Fields {
			old[key] = rec.Fields[key]
		}
		if err = s.access.edit(rec, result.Fields, in.Fields); err != nil {
			return err
		}
		if err = s.log(ctx, result, map[string]any{"record": id, "before": old, "after": in.Fields}, "record.updated"); err != nil {
			return err
		}
		result, err = r.project(s.access, result)
		return err
	})
	if err != nil {
		return Record{}, err
	}
	return result, nil
}
