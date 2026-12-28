package engine

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/crumbleerp/flow/schema"
	"github.com/jackc/pgx/v5"
)

var ErrWaiting = errors.New("waiting for portal completion")

type portalRun struct {
	moves  []automatic
	events []string
	steps  []Fields
	count  int
}

func (s session) leave(ctx context.Context, p Placement, g *schema.Portals) error {
	if g == nil {
		return nil
	}
	tag, err := s.Exec(ctx, `UPDATE flow.visits SET departed=now()
 WHERE parent=$1 AND departed IS NULL AND (completed IS NOT NULL OR $2)`, p.ID, g.Wait == "none")
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrWaiting
	}
	return nil
}

func (s session) enter(ctx context.Context, id ID, board string, st schema.Stage) error {
	if st.When.Enter.Move != "" {
		s.run.moves = append(s.run.moves, automatic{board, st.ID, st.When.Enter.Move})
	}
	if st.Portals == nil && st.Outcome == "" {
		return nil
	}
	rec, err := s.get(ctx, id)
	if err != nil {
		return err
	}
	p, ok := placement(rec, board)
	if !ok {
		return ErrMissing
	}
	if st.Outcome != "" {
		return s.finish(ctx, rec, p, st.Outcome)
	}
	var visit ID
	if err = s.QueryRow(ctx, `INSERT INTO flow.visits(parent,stage,revision) VALUES($1,$2,$3) RETURNING id::text`, p.ID, p.Stage, s.revision).Scan(&visit); err != nil {
		return err
	}
	for _, target := range slices.Sorted(maps.Keys(st.Portals.Open)) {
		s.run.count++
		if s.run.count > 128 {
			return errors.New("portal command limit exceeded")
		}
		if err := s.open(ctx, rec.ID, visit, p, target, st.Portals.Open[target]); err != nil {
			return err
		}
	}
	return s.resolve(ctx, id, visit, *st.Portals)
}

func (s session) open(ctx context.Context, id, visit ID, parent Placement, board string, rule schema.Portal) error {
	rec, err := s.get(ctx, id)
	if err != nil {
		return err
	}
	if _, ok := placement(rec, board); ok {
		return ErrConflict
	}
	entry := stage(s.def.Boards[board], rule.Stage)
	if !entry.Entry.Portal || rec.Schema != s.def.Boards[board].Schema {
		return ErrEntry
	}
	if err = s.guard(rec.Schema, entry, rec.Fields, false); err != nil {
		return err
	}
	watched := Fields{}
	for _, path := range rule.Watch {
		key := strings.TrimPrefix(path, "record.")
		watched[key] = rec.Fields[key]
	}
	details := Fields{"visit": visit, "parent": parent.ID, "board": board}
	if rule.Repeat == "reuse" {
		var child ID
		var outcome string
		err = s.QueryRow(ctx, `INSERT INTO flow.branches(visit,board,child,watched,outcome,reused)
   SELECT $1,$2,b.child,b.watched,b.outcome,true
   FROM flow.branches b JOIN flow.visits v ON b.visit=v.id
   JOIN flow.placements p ON p.id=v.parent
   WHERE p.record=$3 AND p.board=$4 AND v.stage=$5 AND v.revision=$6
     AND b.board=$2 AND b.watched=$7 AND b.outcome IS NOT NULL
   ORDER BY v.id DESC LIMIT 1 RETURNING child::text,outcome`, visit, board, id, parent.Board, parent.Stage, s.revision, watched).Scan(&child, &outcome)
		if err == nil {
			details["child"], details["outcome"] = child, outcome
			s.run.steps = append(s.run.steps, details)
			s.run.events = append(s.run.events, "portal.reused")
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	if err = s.place(ctx, id, board, rule.Stage); err != nil {
		return err
	}
	patch, err := s.effects(ctx, rec, "", false, &entry.When.Enter)
	if err != nil {
		return err
	}
	if err = s.write(ctx, rec, patch); err != nil {
		return err
	}
	var child ID
	if err = s.QueryRow(ctx, `INSERT INTO flow.branches(visit,board,child,watched)
 SELECT $1,$2,id,$3 FROM flow.placements WHERE record=$4 AND board=$2 AND completed IS NULL
 RETURNING child::text`, visit, board, watched, id).Scan(&child); err != nil {
		return err
	}
	details["child"], details["fields"] = child, patch
	s.run.steps = append(s.run.steps, details)
	s.run.events = append(s.run.events, "portal.opened", "placement.created", "stage.entered")
	s.run.events = append(s.run.events, entry.When.Enter.Emit...)
	return s.enter(ctx, id, board, entry)
}

func (s session) finish(ctx context.Context, rec Record, p Placement, outcome string) error {
	var visit ID
	err := s.QueryRow(ctx, `UPDATE flow.branches SET outcome=$2 WHERE child=$1 AND outcome IS NULL RETURNING visit::text`, p.ID, outcome).Scan(&visit)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err = s.Exec(ctx, "UPDATE flow.placements SET completed=now() WHERE id=$1", p.ID); err != nil {
		return err
	}
	var board, key string
	if err = s.QueryRow(ctx, `SELECT p.board,v.stage FROM flow.visits v JOIN flow.placements p ON v.parent=p.id WHERE v.id=$1`, visit).Scan(&board, &key); err != nil {
		return err
	}
	g := stage(s.def.Boards[board], key).Portals
	if g == nil {
		return ErrState
	}
	s.run.events = append(s.run.events, "placement.completed")
	s.run.steps = append(s.run.steps, Fields{"visit": visit, "child": p.ID, "outcome": outcome})
	return s.resolve(ctx, rec.ID, visit, *g)
}

func (s session) resolve(ctx context.Context, id, visit ID, g schema.Portals) error {
	// Only the first satisfied completion for a visit may run the handler.
	var current bool
	err := s.QueryRow(ctx, `UPDATE flow.visits SET completed=now()
 WHERE id=$1 AND completed IS NULL AND
 (SELECT CASE WHEN $2 THEN bool_or(outcome IS NOT NULL) ELSE bool_and(outcome IS NOT NULL) END
 FROM flow.branches WHERE visit=$1) RETURNING departed IS NULL`, visit, g.Wait == "any").Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	s.run.events = append(s.run.events, "portal.completed")
	if !current {
		return nil
	}
	rec, err := s.get(ctx, id)
	if err != nil {
		return err
	}
	effect := g.When.Completed
	if effect.Move != "" {
		var m automatic
		if err = s.QueryRow(ctx, "SELECT p.board,v.stage FROM flow.visits v JOIN flow.placements p ON p.id=v.parent WHERE v.id=$1", visit).Scan(&m.board, &m.from); err != nil {
			return err
		}
		m.to = effect.Move
		s.run.moves = append(s.run.moves, m)
	}
	patch, err := s.effects(ctx, rec, "", false, &effect)
	if err != nil {
		return err
	}
	if err = s.write(ctx, rec, patch); err != nil {
		return err
	}
	s.run.events = append(s.run.events, effect.Emit...)
	s.run.steps = append(s.run.steps, Fields{"visit": visit, "fields": patch})
	return nil
}
