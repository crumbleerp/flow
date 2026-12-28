package engine

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

type Links struct {
	Kind  string
	After ID
	Limit int
}

// Relations returns canonical edges even when following an inverse name.
func (a *App) Relations(ctx context.Context, id ID, in Links) ([]Relation, error) {
	if in.Limit == 0 {
		in.Limit = 100
	}
	if in.Limit < 1 || in.Limit > 1000 {
		return nil, errors.New("limit must be between 1 and 1000")
	}
	out := []Relation{}
	err := a.run(ctx, func(s session) error {
		source, err := s.endpoint(ctx, id, "view")
		if err != nil {
			return err
		}
		var d direction
		if in.Kind != "" {
			d, err = s.direction(in.Kind)
			if err != nil {
				return err
			}
		}
		forward := in.Kind == "" || !d.reverse
		backward := in.Kind == "" || d.reverse || d.Symmetric
		batch := in.Limit
		for {
			rows, err := s.Query(ctx, `SELECT l.id::text,l.kind,l.source::text,l.target::text
   FROM flow.relations l JOIN flow.records r ON r.id=CASE WHEN l.source=$1 THEN l.target ELSE l.source END
   WHERE l.deleted IS NULL AND r.deleted IS NULL AND r.archived IS NULL
   AND (($2 AND l.source=$1) OR ($3 AND l.target=$1))
   AND ($4='' OR l.kind=$4) AND ($5='' OR l.id>nullif($5,'')::uuid)
   ORDER BY l.id LIMIT $6`, source, forward, backward, d.kind, string(in.After), batch)
			if err != nil {
				return err
			}
			page, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Relation])
			if err != nil {
				return err
			}
			var ids []string
			if s.access != nil {
				for _, link := range page {
					ids = append(ids, string(link.other(source)))
				}
			}
			allowed, err := s.endpoints(ctx, ids, "view")
			if err != nil {
				return err
			}
			for _, link := range page {
				in.After = link.ID
				if s.access != nil && !allowed[link.other(source)] {
					continue
				}
				out = append(out, link)
				if len(out) == in.Limit {
					return nil
				}
			}
			if len(page) < batch {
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

func (r Relation) other(id ID) ID {
	if r.Source == id {
		return r.Target
	}
	return r.Source
}
