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
	var result Record
	if len(in.Fields) == 0 {
		return result, errors.New("provide fields to edit")
	}
	err := a.run(ctx, func(s session) error {
		rec, err := s.lock(ctx, id, in.Version)
		if err != nil {
			return err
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
		result, err = s.access.project(result)
		return err
	})
	if err != nil {
		return Record{}, err
	}
	return result, nil
}
