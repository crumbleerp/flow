package engine

import (
	"context"

	"maps"
	"slices"
	"strings"

	"github.com/crumbleerp/flow/schema"
	"github.com/jackc/pgx/v5"
)

type Create struct {
	Parent ID
	Stage  string
	Fields Fields
}

func (r Records) Create(ctx context.Context, input Create) (Record, error) {
	var result Record
	err := r.app.run(ctx, func(s session) error {
		b, ok := s.def.Boards[r.board]
		if !ok {
			return ErrBoard
		}
		if err := s.access.write(r.board, "create", nil, nil, input.Fields); err != nil {
			return err
		}
		var stage schema.Stage
		for _, st := range b.Stages {
			if st.ID == input.Stage || input.Stage == "" && st.Initial {
				stage = st
				break
			}
		}
		if !stage.Entry.Create {
			return ErrEntry
		}
		spec := s.def.Schemas[b.Schema]
		if err := spec.Check(input.Fields, false); err != nil {
			return err
		}
		if err := s.guard(b.Schema, stage, input.Fields, true); err != nil {
			return err
		}
		patch, err := s.effects(ctx, Record{Schema: b.Schema, Fields: input.Fields}, "", true, &stage.When.Enter)
		if err != nil {
			return err
		}
		fields, err := spec.Prepare(input.Fields, patch)
		if err != nil {
			return err
		}
		if err := s.access.write(r.board, "create", nil, fields, input.Fields); err != nil {
			return err
		}
		if err := s.lockBoard(ctx, r.board); err != nil {
			return err
		}
		var id ID
		if err := s.QueryRow(ctx, "INSERT INTO flow.records(schema) VALUES($1) RETURNING id::text", b.Schema).Scan(&id); err != nil {
			return err
		}
		table := pgx.Identifier{"data", b.Schema}.Sanitize()
		columns := []string{"id"}
		for _, k := range slices.Sorted(maps.Keys(fields)) {
			columns = append(columns, pgx.Identifier{k}.Sanitize())
		}
		names := strings.Join(columns, ",")
		fields["id"] = id
		if _, err := s.Exec(ctx, "INSERT INTO "+table+" ("+names+") SELECT "+names+" FROM jsonb_populate_record(NULL::"+table+", $1)", fields); err != nil {
			return err
		}
		initial, err := s.place(ctx, id, r.board, stage.ID)
		if err != nil {
			return err
		}
		s.emit(initial, "", "record.created", "placement.created", "stage.entered")
		s.emit(initial, "", stage.When.Enter.Emit...)
		if err := s.arrive(ctx, id, r.board, stage); err != nil {
			return err
		}
		result, err = s.get(ctx, id)
		if err != nil {
			return err
		}
		if err = s.access.write(r.board, "create", nil, result.Fields, input.Fields); err != nil {
			return err
		}
		var parent Relation
		if input.Parent != "" {
			parent, err = s.link(ctx, id, "parent", input.Parent)
			if err != nil {
				return err
			}
		}
		if err = s.log(ctx, result, result); err != nil {
			return err
		}
		if parent.ID != "" {
			if err = s.logRelation(ctx, parent, "relation.created"); err != nil {
				return err
			}
		}
		result, err = r.project(s.access, result)
		return err
	})
	if err != nil {
		return Record{}, err
	}
	return result, nil
}

func (s session) lockBoard(ctx context.Context, boards ...string) error {
	// Lock reachable boards in a global order before taking the record lock.
	parents := map[string][]string{}
	for parent, b := range s.def.Boards {
		for _, st := range b.Stages {
			if st.Portals != nil && st.Portals.When.Completed.Move != "" {
				for child := range st.Portals.Open {
					parents[child] = append(parents[child], parent)
				}
			}
		}
	}
	seen := map[string]bool{}
	var visit func(string)
	visit = func(key string) {
		if seen[key] {
			return
		}
		seen[key] = true
		for _, parent := range parents[key] {
			visit(parent)
		}
		for _, st := range s.def.Boards[key].Stages {
			if st.Portals != nil {
				for child := range st.Portals.Open {
					visit(child)
				}
			}
		}
	}
	for _, board := range boards {
		visit(board)
	}
	for _, key := range slices.Sorted(maps.Keys(seen)) {
		if _, err := s.Exec(ctx, "SELECT pg_advisory_xact_lock(2,hashtext($1))", key); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) Get(ctx context.Context, id ID) (Record, error) {
	var result Record
	err := a.run(ctx, func(s session) error {
		var err error
		result, err = s.get(ctx, id)
		if err != nil {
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

func (s session) get(ctx context.Context, id ID) (Record, error) {
	rec := Record{ID: id}
	err := s.QueryRow(ctx, "SELECT id::text,schema,version FROM flow.records WHERE id=$1 AND archived IS NULL AND deleted IS NULL FOR SHARE", id).Scan(&rec.ID, &rec.Schema, &rec.Version)
	if err != nil {
		return rec, err
	}
	var data, placements []byte
	table := pgx.Identifier{"data", rec.Schema}.Sanitize()
	err = s.QueryRow(ctx, `SELECT to_jsonb(d)-'id'-'schema',
 (SELECT coalesce(jsonb_agg(`+placementSQL+` ORDER BY p.board),'[]')
 FROM flow.placements p WHERE record=d.id AND completed IS NULL) FROM `+table+" d WHERE d.id=$1", id).Scan(&data, &placements)
	if err != nil {
		return rec, err
	}
	if err = decode(data, &rec.Fields); err != nil {
		return rec, err
	}
	maps.DeleteFunc(rec.Fields, func(_ string, v any) bool { return v == nil })
	if err = s.reviews(placements, &rec); err != nil {
		return rec, err
	}
	return rec, nil
}

func (s session) log(ctx context.Context, r Record, changes any, events ...string) error {
	s.emit(Placement{}, "", events...)
	if len(s.run.steps) > 0 {
		changes = Fields{"change": changes, "portals": s.run.steps}
	}
	var op ID
	if err := s.QueryRow(ctx, "INSERT INTO flow.history(record,version,actor,changes) VALUES($1,$2,$3,$4) RETURNING id::text", r.ID, r.Version, s.actor, changes).Scan(&op); err != nil {
		return err
	}
	return s.publish(ctx, op, changes, r.Fields)
}

func (s session) publish(ctx context.Context, op ID, changes any, fields Fields) error {
	var after Fields
	if s.run.before != nil {
		after = fields
	}
	// Diff the final stored values before reserving a contiguous cursor range.
	// A sequence alone allows a later cursor to commit first.
	_, err := s.Exec(ctx, `WITH fields AS (
 SELECT coalesce(jsonb_agg(jsonb_build_object('name','field.changed','payload',
 jsonb_build_object('field',key,'before',$4::jsonb->key,'after',$5::jsonb->key))
 ORDER BY key COLLATE "C"),'[]'::jsonb) AS items
 FROM jsonb_object_keys(coalesce($4::jsonb,'{}') || coalesce($5::jsonb,'{}')) AS keys(key)
 WHERE $4::jsonb->key IS DISTINCT FROM $5::jsonb->key
 ), events AS (
 SELECT $3::jsonb || items AS items FROM fields
 ), batch AS (
 UPDATE flow.stream SET cursor=cursor+jsonb_array_length(events.items) FROM events
 RETURNING cursor-jsonb_array_length(events.items) AS base,events.items
 )
 INSERT INTO flow.outbox(operation,ordinal,event,payload,cursor,board,stage,placement,visit)
 SELECT $1,n,item->>'name',coalesce(item->'payload',$2::jsonb),batch.base+n,item->>'board',item->>'stage',
 (item->>'placement')::uuid,(item->>'visit')::uuid
 FROM batch,jsonb_array_elements(batch.items) WITH ORDINALITY AS e(item,n)`, op, changes, s.run.events, s.run.before, after)
	if err != nil {
		return err
	}
	_, err = s.Exec(ctx, "NOTIFY flow_events")
	return err
}
