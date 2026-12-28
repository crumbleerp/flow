package engine

import (
	"context"
	"errors"
	"strings"

	"github.com/crumbleerp/flow/event"
	"github.com/jackc/pgx/v5"
)

type emission struct {
	Name      string `json:"name"`
	Board     string `json:"board,omitempty"`
	Stage     string `json:"stage,omitempty"`
	Placement ID     `json:"placement,omitempty"`
	Visit     ID     `json:"visit,omitempty"`
}

func (s session) emit(p Placement, visit ID, names ...string) {
	for _, name := range names {
		s.run.events = append(s.run.events, emission{name, p.Board, p.Stage, p.ID, visit})
	}
}

type reader interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

// Events reads committed events in cursor order, starting strictly after after.
func (a *App) Events(ctx context.Context, f event.Filter, after event.Cursor, limit int) ([]event.Event, error) {
	if a.digest != nil {
		return a.replay(ctx, f, after, limit)
	}
	return readEvents(ctx, a.pool, f, after, limit)
}

func readEvents(ctx context.Context, db reader, f event.Filter, after event.Cursor, limit int) ([]event.Event, error) {
	if err := f.Validate(); err != nil {
		return nil, err
	}
	if limit == 0 {
		limit = 100
	}
	if after < 0 || limit < 1 || limit > 1000 {
		return nil, errors.New("expected nonnegative cursor and limit between 1 and 1000")
	}
	name := f.Name
	match := "o.event=$3"
	if strings.HasSuffix(name, "*") {
		match = "starts_with(o.event,$3)"
		name = strings.TrimSuffix(name, "*")
	}
	rows, err := db.Query(ctx, `SELECT o.id::text,o.cursor,o.event,h.id::text,o.ordinal,coalesce(h.record::text,l.source::text,c.record::text,f.record::text,''),coalesce(h.attachment::text,''),coalesce(h.comment::text,f.comment::text,''),coalesce(h.relation::text,''),
 coalesce(h.version,0),h.actor,h.created,coalesce(o.board,''),coalesce(o.stage,''),
 coalesce(o.placement::text,''),coalesce(o.visit::text,''),o.payload
 FROM flow.outbox o JOIN flow.history h ON h.id=o.operation LEFT JOIN flow.relations l ON l.id=h.relation LEFT JOIN flow.comments c ON c.id=h.comment LEFT JOIN flow.files f ON f.id=h.attachment
 WHERE o.cursor>$1 AND `+match+`
 AND ($4='' OR nullif($4,'')::uuid IN (h.record,l.source,l.target,c.record,f.record))
 AND ($5='' OR o.board=$5) AND ($6='' OR o.stage=$6)
 AND ($7='' OR o.placement=nullif($7,'')::uuid)
 AND ($8='' OR o.visit=nullif($8,'')::uuid)
 AND ($9='' OR (o.event='field.changed' AND o.payload->>'field'=$9))
 ORDER BY o.cursor LIMIT $2`, after, limit, name, string(f.Record), f.Board, f.Stage, string(f.Placement), string(f.Visit), f.Field)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []event.Event{}
	for rows.Next() {
		var e event.Event
		var data []byte
		if err := rows.Scan(&e.ID, &e.Cursor, &e.Name, &e.Operation, &e.Ordinal, &e.Record, &e.Attachment, &e.Comment, &e.Relation, &e.Version, &e.Actor, &e.Created, &e.Board, &e.Stage, &e.Placement, &e.Visit, &data); err != nil {
			return nil, err
		}
		if err := decode(data, &e.Payload); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}
