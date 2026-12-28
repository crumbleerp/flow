package engine

import "context"

type Attach struct {
	Version int64
	Stage   string
}

func (s session) place(ctx context.Context, id ID, board, stage string) (Placement, error) {
	p := Placement{Board: board, Stage: stage}
	err := s.QueryRow(ctx, `INSERT INTO flow.placements(record,board,stage,position)
 SELECT $1,$2,$3,coalesce(max(position),0)+1 FROM flow.placements
 WHERE board=$2 AND stage=$3 AND completed IS NULL RETURNING id::text,position::text`, id, board, stage).Scan(&p.ID, &p.Position)
	return p, err
}

// Attach starts a separate placement without cloning the record.
func (r Records) Attach(ctx context.Context, id ID, in Attach) (Record, error) {
	var result Record
	err := r.app.run(ctx, func(s session) error {
		board, ok := s.def.Boards[r.board]
		if !ok {
			return ErrBoard
		}
		entry := stage(board, in.Stage)
		if !entry.Entry.Attach {
			return ErrEntry
		}
		if err := s.lockBoard(ctx, r.board); err != nil {
			return err
		}
		rec, err := s.lock(ctx, id, in.Version)
		if err != nil {
			return err
		}
		if err = s.access.write(r.board, "attach", rec.Fields, nil, nil); err != nil {
			return err
		}
		if rec.Schema != board.Schema {
			return ErrEntry
		}
		if _, found := placement(rec, r.board); found {
			return ErrConflict
		}
		if err := s.guard(board.Schema, entry, rec.Fields, false); err != nil {
			return err
		}
		p, err := s.place(ctx, id, r.board, in.Stage)
		if err != nil {
			return err
		}
		patch, err := s.effects(ctx, rec, "", false, &entry.When.Enter)
		if err != nil {
			return err
		}
		if err = s.write(ctx, rec, patch); err != nil {
			return err
		}
		s.emit(p, "", "placement.created", "stage.entered")
		s.emit(p, "", entry.When.Enter.Emit...)
		if err = s.arrive(ctx, id, r.board, entry); err != nil {
			return err
		}
		result, err = s.bump(ctx, id)
		if err != nil {
			return err
		}

		if err = s.access.write(r.board, "attach", rec.Fields, result.Fields, nil); err != nil {
			return err
		}
		if err = s.log(ctx, result, map[string]any{"record": id, "placement": p, "fields": patch}); err != nil {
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
