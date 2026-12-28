package engine

import (
	"context"
	"errors"

	"github.com/crumbleerp/flow/schema"
	"github.com/jackc/pgx/v5"
)

var (
	ErrRelation    = errors.New("invalid relation")
	ErrCycle       = errors.New("relation would create a cycle")
	ErrCardinality = errors.New("relation cardinality exceeded")
)

type Relation struct {
	ID     ID     `json:"id"`
	Kind   string `json:"kind"`
	Source ID     `json:"source"`
	Target ID     `json:"target"`
}

type direction struct {
	schema.Relation
	kind    string
	reverse bool
}

func (s session) direction(key string) (direction, error) {
	defs := s.def.Links()
	if r, ok := defs[key]; ok {
		return direction{r, key, false}, nil
	}
	for name, r := range defs {
		if key != "" && r.Inverse == key {
			return direction{r, name, true}, nil
		}
	}
	return direction{}, ErrRelation
}

func (s session) endpoint(ctx context.Context, id ID, action string) (ID, error) {
	rec, err := s.get(ctx, id)
	if err != nil {
		return "", err
	}
	if s.access == nil {
		return rec.ID, nil
	}
	visible := false
	for _, pl := range rec.Placements {
		if !s.access.allows(pl.Board, "view", rec.Fields) {
			continue
		}
		visible = true
		if s.access.allows(pl.Board, action, rec.Fields) {
			return rec.ID, nil
		}
	}
	if !visible {
		return "", ErrMissing
	}
	return "", ErrDenied
}

func (a *App) Link(ctx context.Context, source ID, kind string, target ID) (Relation, error) {
	var out Relation
	err := a.run(ctx, func(s session) error {
		var err error
		out, err = s.link(ctx, source, kind, target)
		if err != nil {
			return err
		}
		return s.logRelation(ctx, out, "relation.created")
	})
	if err != nil {
		return Relation{}, err
	}
	return out, nil
}

func (s session) link(ctx context.Context, source ID, kind string, target ID) (Relation, error) {
	d, err := s.direction(kind)
	if err != nil {
		return Relation{}, err
	}
	source, err = s.endpoint(ctx, source, "link")
	if err != nil {
		return Relation{}, err
	}
	target, err = s.endpoint(ctx, target, "link")
	if err != nil {
		return Relation{}, err
	}
	if source == target {
		return Relation{}, ErrRelation
	}
	if d.reverse || d.Symmetric && source > target {
		source, target = target, source
	}
	// Lock in a separate statement. Under READ COMMITTED the next query sees
	// the preceding writer's new path even when the endpoints are disjoint.
	if d.Acyclic || d.Cardinality == "one" {
		if _, err = s.Exec(ctx, "SELECT pg_advisory_xact_lock(4,hashtext($1))", d.kind); err != nil {
			return Relation{}, err
		}
	}
	if d.Cardinality == "one" {
		var full bool
		err = s.QueryRow(ctx, `SELECT EXISTS(SELECT FROM flow.relations WHERE kind=$1 AND deleted IS NULL AND
  (source=$2 OR ($4 AND (target=$2 OR source=$3 OR target=$3))))`, d.kind, source, target, d.Symmetric).Scan(&full)
		if err != nil {
			return Relation{}, err
		}
		if full {
			return Relation{}, ErrCardinality
		}
	}
	if d.Acyclic {
		var cycle bool
		err = s.QueryRow(ctx, `WITH RECURSIVE reachable(id) AS (
   SELECT $3::uuid UNION
   SELECT CASE WHEN r.source=p.id THEN r.target ELSE r.source END
   FROM reachable p JOIN flow.relations r ON r.source=p.id OR ($4 AND r.target=p.id)
   WHERE r.kind=$1 AND r.deleted IS NULL
  ) SELECT EXISTS(SELECT FROM reachable WHERE id=$2)`, d.kind, source, target, d.Symmetric).Scan(&cycle)
		if err != nil {
			return Relation{}, err
		}
		if cycle {
			return Relation{}, ErrCycle
		}
	}
	out := Relation{Kind: d.kind, Source: source, Target: target}
	err = s.QueryRow(ctx, "INSERT INTO flow.relations(kind,source,target) VALUES($1,$2,$3) RETURNING id::text", d.kind, source, target).Scan(&out.ID)
	return out, err
}

func (a *App) Unlink(ctx context.Context, id ID) (Relation, error) {
	var out Relation
	err := a.run(ctx, func(s session) error {
		err := s.QueryRow(ctx, "SELECT id::text,kind,source::text,target::text FROM flow.relations WHERE id=$1 AND deleted IS NULL", id).Scan(&out.ID, &out.Kind, &out.Source, &out.Target)
		if err != nil {
			return err
		}
		for _, endpoint := range []ID{out.Source, out.Target} {
			if _, err = s.endpoint(ctx, endpoint, "link"); err != nil {
				return err
			}
		}
		tag, err := s.Exec(ctx, "UPDATE flow.relations SET deleted=clock_timestamp() WHERE id=$1 AND deleted IS NULL", id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrMissing
		}
		return s.logRelation(ctx, out, "relation.deleted")
	})
	if err != nil {
		return Relation{}, err
	}
	return out, nil
}

func (s session) logRelation(ctx context.Context, r Relation, name string) error {
	var op ID
	if err := s.QueryRow(ctx, "INSERT INTO flow.history(relation,actor,changes) VALUES($1,$2,$3) RETURNING id::text", r.ID, s.actor, r).Scan(&op); err != nil {
		return err
	}
	s.run = &portalRun{}
	s.emit(Placement{}, "", name)
	return s.publish(ctx, op, r, nil)
}

func (s session) detach(ctx context.Context, id ID) error {
	rows, err := s.Query(ctx, `UPDATE flow.relations SET deleted=clock_timestamp()
 WHERE deleted IS NULL AND (source=$1 OR target=$1)
 RETURNING id::text,kind,source::text,target::text`, id)
	if err != nil {
		return err
	}
	links, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Relation])
	if err != nil {
		return err
	}
	for _, link := range links {
		if err = s.logRelation(ctx, link, "relation.deleted"); err != nil {
			return err
		}
	}
	return nil
}
