package engine

import (
	"context"
	"maps"

	"github.com/crumbleerp/flow/event"
	"github.com/jackc/pgx/v5"
)

// Check one page under the same row locks as endpoint, fetching only the
// fields and active boards needed for grants. A shared parent is read once.
func (s session) endpoints(ctx context.Context, ids []string, action string) (map[ID]bool, error) {
	if len(ids) == 0 || s.access == nil {
		return nil, nil
	}
	rows, err := s.Query(ctx, `SELECT id::text,schema FROM flow.records
 WHERE id=ANY($1::text[]::uuid[]) AND archived IS NULL AND deleted IS NULL
 ORDER BY id FOR SHARE`, ids)
	if err != nil {
		return nil, err
	}
	bySchema := map[string][]string{}
	var id, key string
	_, err = pgx.ForEachRow(rows, []any{&id, &key}, func() error {
		bySchema[key] = append(bySchema[key], id)
		return nil
	})
	if err != nil {
		return nil, err
	}
	allowed := map[ID]bool{}
	for name, group := range bySchema {
		table := pgx.Identifier{"data", name}.Sanitize()
		rows, err := s.Query(ctx, `SELECT d.id::text,to_jsonb(d)-'id'-'schema',
 ARRAY(SELECT p.board FROM flow.placements p WHERE p.record=d.id AND p.completed IS NULL)
 FROM `+table+` d WHERE d.id=ANY($1::text[]::uuid[])`, group)
		if err != nil {
			return nil, err
		}
		var data []byte
		var boards []string
		_, err = pgx.ForEachRow(rows, []any{&id, &data, &boards}, func() error {
			var fields Fields
			if err := decode(data, &fields); err != nil {
				return err
			}
			maps.DeleteFunc(fields, func(_ string, v any) bool { return v == nil })
			for _, board := range boards {
				if s.access.allows(board, "view", fields) && s.access.allows(board, action, fields) {
					allowed[ID(id)] = true
					break
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return allowed, nil
}

func (s session) eventEndpoints(ctx context.Context, page []event.Event) (map[ID]bool, error) {
	var ids []string
	for _, e := range page {
		if e.Relation != "" {
			target, _ := e.Payload["target"].(string)
			ids = append(ids, string(e.Record), target)
		}
	}
	return s.endpoints(ctx, ids, "events")
}
