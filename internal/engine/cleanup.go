package engine

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Cleanup processes one row per transaction. Keep the row locked until delete
// finishes so a concurrent Post cannot claim an abandoned upload.
func (a *App) Cleanup(ctx context.Context, limit int) (int, error) {
	if limit == 0 {
		limit = 100
	}
	if limit < 1 || limit > 1000 {
		return 0, errors.New("expected limit between 1 and 1000")
	}
	for n := 0; n < limit; n++ {
		done := false
		err := a.manage(ctx, func(s session) error {
			store, err := s.store()
			if err != nil {
				return err
			}
			var id string
			var staged, purge bool
			err = s.QueryRow(ctx, `WITH cutoff AS (SELECT now()-interval '24 hours' AS ts)
 SELECT id::text,staged,ready IS NULL OR coalesce(removed<ts,false) OR (scope<>'card' AND comment IS NULL AND ready<ts)
 FROM flow.files,cutoff WHERE NOT purged AND expires<ts
 AND (staged OR ready IS NULL OR coalesce(removed<ts,false) OR (scope<>'card' AND comment IS NULL AND ready<ts))
 ORDER BY expires LIMIT 1 FOR UPDATE OF files SKIP LOCKED`).Scan(&id, &staged, &purge)
			if errors.Is(err, pgx.ErrNoRows) {
				done = true
				return nil
			}
			if err != nil {
				return err
			}
			if staged {
				if err = store.Delete(ctx, id, false); err != nil {
					return err
				}
			}
			if purge {
				if err = store.Delete(ctx, id, true); err != nil {
					return err
				}
			}
			_, err = s.Exec(ctx, "UPDATE flow.files SET staged=false,purged=$2 WHERE id=$1", id, purge)
			return err
		})
		if err != nil || done {
			return n, err
		}
	}
	return limit, nil
}
