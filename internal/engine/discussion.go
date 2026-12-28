package engine

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrComment = errors.New("invalid comment, scope or content")
var ErrResolved = errors.New("thread is resolved")

type Scope struct {
	Type string `json:"type"`
	ID   string `json:"id,omitempty"`
}
type Part struct {
	Attachment ID     `json:"attachment,omitempty"`
	Type       string `json:"type"`
	Text       string `json:"text,omitempty"`
	Identity   ID     `json:"identity,omitempty"`
}
type Post struct {
	Scope   Scope
	Parent  ID
	Content []Part
}
type Comments struct {
	Scope         Scope
	Parent, After ID
	Limit         int
}
type Reaction struct {
	Symbol string `json:"symbol"`
	Count  int    `json:"count"`
	Mine   bool   `json:"mine"`
}
type Comment struct {
	ID        ID         `json:"id"`
	Scope     Scope      `json:"scope"`
	Root      ID         `json:"root"`
	Parent    ID         `json:"parent,omitempty"`
	Actor     string     `json:"actor"`
	Created   time.Time  `json:"created"`
	Content   []Part     `json:"content"`
	Version   int        `json:"version"`
	Pinned    bool       `json:"pinned"`
	Resolved  bool       `json:"resolved"`
	Deleted   bool       `json:"deleted"`
	Replies   int        `json:"replies"`
	Reactions []Reaction `json:"reactions"`
}

func (s session) discussion(ctx context.Context, scope Scope, events bool) (ID, Placement, error) {
	var pl Placement
	if (scope.Type == "instance") != (scope.ID == "") {
		return "", pl, ErrComment
	}
	switch scope.Type {
	case "instance", "service":
		if scope.Type == "service" {
			if _, ok := s.def.Services[scope.ID]; !ok || s.access != nil && scope.ID != s.service {
				return "", pl, ErrMissing
			}
		}
		if s.access != nil && !s.chat[scope.Type] {
			return "", pl, ErrDenied
		}
		return "", pl, nil
	case "record", "placement":
		id := ID(scope.ID)
		if scope.Type == "placement" {
			if err := s.QueryRow(ctx, "SELECT record::text FROM flow.placements WHERE id=$1", id).Scan(&id); err != nil {
				return "", pl, err
			}
		}
		rec, err := s.get(ctx, id)
		if err != nil {
			return "", pl, err
		}
		if scope.Type == "record" && string(rec.ID) != scope.ID {
			return "", pl, ErrComment
		}
		for _, p := range rec.Placements {
			if scope.Type == "placement" && string(p.ID) != scope.ID {
				continue
			}
			if !s.access.allows(p.Board, "view", rec.Fields) || !s.access.allows(p.Board, "discuss", rec.Fields) || events && !s.access.allows(p.Board, "events", rec.Fields) {
				continue
			}
			if scope.Type == "placement" {
				pl = p
			}
			return rec.ID, pl, nil
		}
		return "", pl, ErrMissing
	default:
		return "", pl, ErrComment
	}
}

func (s session) parts(ctx context.Context, content []Part) error {
	if len(content) < 1 || len(content) > 64 {
		return ErrComment
	}
	size := 0
	for _, p := range content {
		switch p.Type {
		case "text":
			size += len(p.Text)
			if p.Attachment != "" || p.Identity != "" || strings.TrimSpace(p.Text) == "" || size > 65536 {
				return ErrComment
			}
		case "mention":
			if p.Attachment != "" || p.Text != "" || p.Identity == "" {
				return ErrComment
			}
			var ok bool
			if err := s.QueryRow(ctx, "SELECT EXISTS(SELECT FROM flow.identities WHERE id=$1)", p.Identity).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrComment
			}
		case "image", "audio", "video", "file":
			if s.def.Storage == nil {
				return ErrDisabled
			}
			if p.Text != "" || p.Identity != "" || p.Attachment == "" {
				return ErrComment
			}
		default:
			return ErrComment
		}
	}
	return nil
}

const projection = `SELECT c.id::text,c.scope,c.target,c.root::text,coalesce(c.parent::text,''),c.actor,c.created,c.content,c.version,c.pinned,c.resolved,c.deleted,
 (SELECT count(*) FROM flow.comments WHERE parent=c.id),
 (SELECT coalesce(jsonb_agg(jsonb_build_object('symbol',symbol,'count',n,'mine',mine) ORDER BY symbol),'[]')
 FROM (SELECT symbol,count(*) n,bool_or(actor=$1) mine FROM flow.reactions WHERE comment=c.id GROUP BY symbol) r)
 FROM flow.comments c `

func scanComment(row pgx.Row) (Comment, error) {
	var c Comment
	err := row.Scan(&c.ID, &c.Scope.Type, &c.Scope.ID, &c.Root, &c.Parent, &c.Actor, &c.Created, &c.Content, &c.Version, &c.Pinned, &c.Resolved, &c.Deleted, &c.Replies, &c.Reactions)
	return c, err
}
func (s session) comment(ctx context.Context, id ID) (Comment, error) {
	return scanComment(s.QueryRow(ctx, projection+"WHERE c.id=$2", s.actor, id))
}
func (a *App) Comments(ctx context.Context, in Comments) ([]Comment, error) {
	if in.Limit == 0 {
		in.Limit = 100
	}
	if in.Limit < 1 || in.Limit > 1000 {
		return nil, ErrComment
	}
	var out []Comment
	err := a.run(ctx, func(s session) error {
		if in.Parent != "" {
			if in.Scope != (Scope{}) {
				return ErrComment
			}
			parent, err := s.comment(ctx, in.Parent)
			if err != nil {
				return err
			}
			in.Scope = parent.Scope
		}
		if _, _, err := s.discussion(ctx, in.Scope, false); err != nil {
			return err
		}
		query := projection + "WHERE scope=$2 AND target=$3 AND ($4='' OR c.id>nullif($4,'')::uuid)"
		args := []any{s.actor, in.Scope.Type, in.Scope.ID, string(in.After), in.Limit}
		if in.Parent == "" {
			query += " AND parent IS NULL"
		} else {
			query += " AND parent=$6"
			args = append(args, in.Parent)
		}
		rows, err := s.Query(ctx, query+" ORDER BY c.id LIMIT $5", args...)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Comment, error) { return scanComment(row) })
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
