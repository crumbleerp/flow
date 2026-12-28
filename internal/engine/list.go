package engine

import (
	"context"
	"errors"
	"maps"

	"github.com/jackc/pgx/v5"
)

type Linked struct {
	Record ID
	Kind   string
}

type List struct {
	Linked *Linked
	Where  []string
	Order  []string
	Stage  string
	Limit  int
}

// List reads a board in YAML stage order and numeric placement order.
func (r Records) List(ctx context.Context, in List) ([]Record, error) {
	if in.Limit == 0 {
		in.Limit = 100
	}
	if in.Limit < 1 || in.Limit > 1000 {
		return nil, errors.New("limit must be between 1 and 1000")
	}
	records := []Record{}
	err := r.app.run(ctx, func(s session) error {
		b, ok := s.def.Boards[r.board]
		if !ok {
			return ErrBoard
		}
		if in.Stage != "" && stage(b, in.Stage).ID == "" {
			return ErrMissing
		}
		var ids []string
		for _, st := range b.Stages {
			ids = append(ids, st.ID)
		}
		table := pgx.Identifier{"data", b.Schema}.Sanitize()
		stageFilter := ""
		args := []any{r.board, ids, in.Limit}
		if in.Stage != "" {
			stageFilter = " AND p.stage=$2"
			args[1] = in.Stage
		}
		linked := ""
		if in.Linked != nil {
			d, err := s.direction(in.Linked.Kind)
			if err != nil {
				return err
			}
			source, err := s.endpoint(ctx, in.Linked.Record, "view")
			if err != nil {
				return err
			}
			args = append(args, d.kind, source, !d.reverse, d.reverse || d.Symmetric)
			linked = ` AND EXISTS(SELECT FROM flow.relations l WHERE l.kind=$4 AND l.deleted IS NULL
   AND (($6 AND l.source=$5 AND l.target=r.id) OR ($7 AND l.target=$5 AND l.source=r.id))) `
		}
		tail, args, err := in.compile(s.def.Schemas[b.Schema], s.access, r.board, args)
		if err != nil {
			return err
		}
		const projection = `SELECT r.id::text,r.version,to_jsonb(d)-'id'-'schema' AS fields,jsonb_build_array(` + placementSQL + `) AS placements`
		source := `
   FROM flow.placements p JOIN flow.records r ON r.id=p.record JOIN ` + table + ` d ON d.id=r.id
   WHERE p.board=$1 AND p.completed IS NULL
   AND r.archived IS NULL AND r.deleted IS NULL
   ` + stageFilter + linked + tail
		query := projection + source
		if in.byStage() {
			// Bound each stage scan using active_position. The limit must follow all
			// visibility and filter predicates, including those on linked records.
			query = `SELECT page.id,page.version,page.fields,page.placements
 FROM unnest($2::text[]) WITH ORDINALITY AS stages(key,idx)
 CROSS JOIN LATERAL (` + projection + ",p.position" + source + `) AS page
 ORDER BY stages.idx,page.position LIMIT $3`
		}
		rows, err := s.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			rec := Record{Schema: b.Schema}
			var placements []byte
			var raw []byte
			if err := rows.Scan(&rec.ID, &rec.Version, &raw, &placements); err != nil {
				return err
			}
			if err := decode(raw, &rec.Fields); err != nil {
				return err
			}
			maps.DeleteFunc(rec.Fields, func(_ string, v any) bool { return v == nil })
			if err := s.reviews(placements, &rec); err != nil {
				return err
			}
			visible, err := s.access.project(rec)
			if err != nil {
				return err
			}
			records = append(records, visible)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return records, nil
}
