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
	var out []Relation
	err := a.run(ctx, func(s session) error {
		source, err := s.endpoint(ctx, id, "view")
		if err != nil {
			return err
		}
		pages, err := s.pages(ctx, []string{string(source)}, in)
		out = pages[source]
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// RelationPages loads the same nested field for one GraphQL list selection.
// Keys are canonical UUIDs produced by List. Recheck access in this transaction.
func RelationPages(ctx context.Context, a *App, ids []string, in Links) (map[ID][]Relation, error) {
	if in.Limit == 0 {
		in.Limit = 100
	}
	if in.Limit < 1 || in.Limit > 1000 || len(ids) > 1000 {
		return nil, ErrRelation
	}
	var out map[ID][]Relation
	err := a.run(ctx, func(s session) error {
		visible, err := s.endpoints(ctx, ids, "view")
		if err != nil {
			return err
		}
		for _, id := range ids {
			if s.access != nil && !visible[ID(id)] {
				return ErrMissing
			}
		}
		out, err = s.pages(ctx, ids, in)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s session) pages(ctx context.Context, ids []string, in Links) (map[ID][]Relation, error) {
	var d direction
	if in.Kind != "" {
		var err error
		d, err = s.direction(in.Kind)
		if err != nil {
			return nil, err
		}
	}
	forward := in.Kind == "" || !d.reverse
	backward := in.Kind == "" || d.reverse || d.Symmetric
	out := make(map[ID][]Relation, len(ids))
	after := make([]string, len(ids))
	for i, id := range ids {
		out[ID(id)] = []Relation{}
		after[i] = string(in.After)
	}
	batch := in.Limit
	for len(ids) > 0 {
		rows, err := s.Query(ctx, `SELECT a.id::text,e.id::text,e.kind,e.source::text,e.target::text
 FROM unnest($1::text[]::uuid[], $5::text[]) AS a(id,cursor)
 JOIN flow.records anchor ON anchor.id=a.id AND anchor.archived IS NULL AND anchor.deleted IS NULL
 CROSS JOIN LATERAL (
   SELECT l.id,l.kind,l.source,l.target
   FROM flow.relations l JOIN flow.records r ON r.id=CASE WHEN l.source=a.id THEN l.target ELSE l.source END
   WHERE l.deleted IS NULL AND r.deleted IS NULL AND r.archived IS NULL
   AND (($2 AND l.source=a.id) OR ($3 AND l.target=a.id))
   AND ($4='' OR l.kind=$4) AND (a.cursor='' OR l.id>nullif(a.cursor,'')::uuid)
   ORDER BY l.id LIMIT $6
 ) e ORDER BY a.id,e.id`, ids, forward, backward, d.kind, after, batch)
		if err != nil {
			return nil, err
		}
		page := map[ID][]Relation{}
		var neighbors []string
		var source ID
		var link Relation
		_, err = pgx.ForEachRow(rows, []any{&source, &link.ID, &link.Kind, &link.Source, &link.Target}, func() error {
			page[source] = append(page[source], link)
			if s.access != nil {
				neighbors = append(neighbors, string(link.other(source)))
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		allowed, err := s.endpoints(ctx, neighbors, "view")
		if err != nil {
			return nil, err
		}
		ids = nil
		after = nil
		for source, links := range page {
			for _, link := range links {
				if s.access != nil && !allowed[link.other(source)] {
					continue
				}
				out[source] = append(out[source], link)
				if len(out[source]) == in.Limit {
					break
				}
			}
			if len(links) == batch && len(out[source]) < in.Limit {
				ids = append(ids, string(source))
				after = append(after, string(links[len(links)-1].ID))
			}
		}
		batch = max(100, batch)
	}
	return out, nil
}

func (r Relation) other(id ID) ID {
	if r.Source == id {
		return r.Target
	}
	return r.Source
}
