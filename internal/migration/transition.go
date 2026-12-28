package migration

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/schema"
	"github.com/jackc/pgx/v5"
)

type statement struct {
	sql  string
	args []any
}

// Advance the in-memory baseline alongside the statements. The normal
// additive planner must still reject every unaccounted difference.
type transition struct {
	old, next schema.Definition
	steps     []statement
	labels    []string
	moves     map[string]map[string]string
}

func (t *transition) add(sql string, args ...any) {
	t.steps = append(t.steps, statement{sql, args})
}

func (t *transition) compile(m config.Migration) error {
	t.moves = map[string]map[string]string{}
	seen := map[string]bool{}
	for i, s := range m.Migrations {
		var err error
		switch {
		case s.Rename != nil:
			r := s.Rename
			err = t.rename(*r)
			t.labels = append(t.labels, "Rename "+r.Field+" to "+r.To)
		case s.Fill != nil:
			f := s.Fill
			if seen[f.Field] {
				err = errors.New("duplicate fill")
			} else {
				err = t.fill(*f)
			}
			seen[f.Field] = true
			t.labels = append(t.labels, "Fill missing "+f.Field)
		case s.Move != nil:
			v := s.Move
			err = t.move(*v)
			t.labels = append(t.labels, "Move "+v.Board+" from "+v.From+" to "+v.To)
		default:
			err = errors.New("missing operation")
		}
		if err != nil {
			return fmt.Errorf("migrations[%d]: %w", i, err)
		}
	}
	return t.boards()
}

func (t *transition) rename(r config.Rename) error {
	id, key, _ := strings.Cut(r.Field, ".")
	prev, next := t.old.Schemas[id], t.next.Schemas[id]
	f, ok := prev.Fields[key]
	_, exists := prev.Fields[r.To]
	_, kept := next.Fields[key]
	target, found := next.Fields[r.To]
	if !ok || exists || kept || !found || !same(f, target) {
		return fmt.Errorf("rename.field: %s must map to an unused key with the same definition", r.Field)
	}
	delete(prev.Fields, key)
	prev.Fields[r.To] = f
	for _, index := range prev.Indexes {
		for i, k := range index.Fields {
			if k == key {
				index.Fields[i] = r.To
			}
		}
	}
	t.add("ALTER TABLE " + table(id) + " RENAME COLUMN " + column(key) + " TO " + column(r.To))
	t.add("INSERT INTO pg_temp.flow_changes(record,change) SELECT id,jsonb_build_object('rename',$1::text,'to',$2::text) FROM "+table(id)+" WHERE "+column(r.To)+" IS NOT NULL", r.Field, r.To)
	return nil
}

func (t *transition) fill(f config.Fill) error {
	id, key, _ := strings.Cut(f.Field, ".")
	prev, ok := t.old.Schemas[id]
	target, found := t.next.Schemas[id].Fields[key]
	if !ok || !found || f.Value == nil {
		return errors.New("fill.field: expected a target field on an existing schema and a non-null value")
	}
	check := target
	check.Managed = false
	if err := (schema.Schema{Fields: map[string]schema.Field{key: check}}).Check(map[string]any{key: f.Value}, false); err != nil {
		return fmt.Errorf("fill.value: %w", err)
	}
	old, exists := prev.Fields[key]
	check = target
	check.Required = false
	if exists && (old.Required || !same(old, check)) {
		return errors.New("fill.field: existing field must be optional and otherwise unchanged")
	}
	tbl, col := table(id), column(key)
	if !exists {
		t.add("ALTER TABLE " + tbl + " ADD COLUMN " + field(key, check))
		if target.Type == "reference" {
			t.add("ALTER TABLE " + tbl + " ADD FOREIGN KEY (" + col + ") REFERENCES " + table(target.Target) + " (id)")
		}
	}
	t.add("WITH filled AS (UPDATE "+tbl+" SET "+col+"=(jsonb_populate_record(NULL::"+tbl+",$1::jsonb))."+col+" WHERE "+col+" IS NULL RETURNING id) INSERT INTO pg_temp.flow_changes(record,change) SELECT id,jsonb_build_object('fill',$2::text) FROM filled", map[string]any{key: f.Value}, f.Field)
	if target.Required {
		t.add("ALTER TABLE " + tbl + " ALTER COLUMN " + col + " SET NOT NULL")
	}
	prev.Fields[key] = target
	return nil
}

func stage(b schema.Board, id string) *schema.Stage {
	for i := range b.Stages {
		if b.Stages[i].ID == id {
			return &b.Stages[i]
		}
	}
	return nil
}

func (t *transition) move(v config.Move) error {
	old, next := t.old.Boards[v.Board], t.next.Boards[v.Board]
	if stage(old, v.From) == nil || stage(next, v.From) != nil || stage(next, v.To) == nil || t.moves[v.Board][v.From] != "" {
		return errors.New("move: expected a removed source stage and a valid destination on the same board")
	}
	if t.moves[v.Board] == nil {
		t.moves[v.Board] = map[string]string{}
	}
	t.moves[v.Board][v.From] = v.To
	// A departed visit can still have a pending child. Retain old labels only
	// once no branch can call back into this stage.
	t.add(`UPDATE flow.visits v SET stage=$3 FROM flow.placements p
 WHERE p.id=v.parent AND p.board=$1 AND v.stage=$2 AND (v.departed IS NULL
 OR EXISTS(SELECT FROM flow.branches b WHERE b.visit=v.id AND b.outcome IS NULL))`, v.Board, v.From, v.To)
	t.add(movePlacements, v.Board, v.From, v.To)
	return nil
}

func (t *transition) boards() error {
	for _, id := range slices.Sorted(maps.Keys(t.old.Boards)) {
		b := t.old.Boards[id]
		next := t.next.Boards[id]
		if b.Schema != next.Schema {
			return fmt.Errorf("boards.%s: cannot remove or rebind a board", id)
		}
		for _, s := range b.Stages {
			if s.Portals != nil {
				for board, p := range s.Portals.Open {
					if dest := t.moves[board][p.Stage]; dest != "" {
						p.Stage = dest
						s.Portals.Open[board] = p
					}
				}
			}
			if t.moves[id] == nil {
				continue
			}
			key := s.ID
			if dest := t.moves[id][key]; dest != "" {
				key = dest
			}
			dst := stage(next, key)
			if dst == nil || dst.Outcome != s.Outcome || !same(dst.Portals, s.Portals) {
				return fmt.Errorf("boards.%s.stages.%s: missing move or incompatible portal or outcome", id, s.ID)
			}
		}
		if t.moves[id] != nil {
			t.old.Boards[id] = next
		}
	}
	return nil
}

const movePlacements = `WITH destination AS (
 SELECT max(position) AS last FROM flow.placements WHERE board=$1 AND stage=$3 AND completed IS NULL
), ordered AS (
 SELECT id, last + row_number() OVER (ORDER BY position,id) AS position
 FROM flow.placements CROSS JOIN destination WHERE board=$1 AND stage=$2 AND completed IS NULL
), moved AS (
 UPDATE flow.placements p SET stage=$3,position=coalesce(o.position,p.position)
 FROM ordered o WHERE p.id=o.id RETURNING p.record
), finished AS (
 UPDATE flow.placements SET stage=$3 WHERE board=$1 AND stage=$2 AND completed IS NOT NULL RETURNING record
)
INSERT INTO pg_temp.flow_changes(record,change) SELECT record,jsonb_build_object('board',$1::text,'from',$2::text,'to',$3::text)
FROM (SELECT record FROM moved UNION SELECT record FROM finished) affected`

// Portal entry may still reach an outcome while a child already in progress
// would be stranded by a route change.
func (t *transition) pending(ctx context.Context, tx pgx.Tx) error {
	if len(t.moves) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT DISTINCT p.board,p.stage FROM flow.branches b
 JOIN flow.placements p ON p.id=b.child WHERE b.outcome IS NULL AND p.board=ANY($1) ORDER BY 1,2`, slices.Collect(maps.Keys(t.moves)))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var board, key string
		if err := rows.Scan(&board, &key); err != nil {
			return err
		}
		if dest := t.moves[board][key]; dest != "" {
			key = dest
		}
		if !t.next.Boards[board].CanFinish(key) {
			return fmt.Errorf("boards.%s.stages.%s: unfinished portal has no reachable outcome", board, key)
		}
	}
	return rows.Err()
}
