package engine

import (
	"context"
	"strings"
	"unicode/utf8"
)

func (s session) logComment(ctx context.Context, c Comment, pl Placement, name string) error {
	payload := Fields{"scope": c.Scope.Type, "target": c.Scope.ID, "root": c.Root, "version": c.Version}
	var op ID
	if err := s.QueryRow(ctx, "INSERT INTO flow.history(comment,actor,changes) VALUES($1,$2,$3) RETURNING id::text", c.ID, s.actor, payload).Scan(&op); err != nil {
		return err
	}
	s.emit(pl, "", name)
	return s.publish(ctx, op, payload, nil)
}

// Serialize replies and moderation on the root, including replies at depth.
func (s session) lockThread(ctx context.Context, id ID) (Comment, bool, error) {
	var resolved bool
	err := s.QueryRow(ctx, `SELECT r.resolved FROM flow.comments c JOIN flow.comments r ON c.root=r.id WHERE c.id=$1 FOR UPDATE OF r`, id).Scan(&resolved)
	if err != nil {
		return Comment{}, false, err
	}
	c, err := s.comment(ctx, id)
	return c, resolved, err
}

func (a *App) Post(ctx context.Context, in Post) (Comment, error) {
	var out Comment
	err := a.run(ctx, func(s session) error {
		var root ID
		var closed bool
		if in.Parent != "" {
			if in.Scope != (Scope{}) {
				return ErrComment
			}
			parent, resolved, err := s.lockThread(ctx, in.Parent)
			if err != nil {
				return err
			}
			root, in.Scope, closed = parent.Root, parent.Scope, resolved
		}
		rec, pl, err := s.discussion(ctx, in.Scope, false)
		if err != nil {
			return err
		}
		if closed {
			return ErrResolved
		}
		if err = s.parts(ctx, in.Content); err != nil {
			return err
		}
		var id ID
		err = s.QueryRow(ctx, `WITH next AS (SELECT uuidv7() id)
 INSERT INTO flow.comments(id,scope,target,record,parent,root,actor,content)
 SELECT id,$1,$2,nullif($3,'')::uuid,nullif($4,'')::uuid,coalesce(nullif($5,'')::uuid,id),$6,$7 FROM next RETURNING id::text`,
			in.Scope.Type, in.Scope.ID, string(rec), string(in.Parent), string(root), s.actor, in.Content).Scan(&id)
		if err != nil {
			return err
		}
		out, err = s.comment(ctx, id)
		if err != nil {
			return err
		}
		if err = s.media(ctx, out, pl, nil); err != nil {
			return err
		}
		return s.logComment(ctx, out, pl, "comment.created")
	})
	if err != nil {
		return Comment{}, err
	}
	return out, nil
}

type changeComment struct {
	action  string
	version int
	content []Part
	symbol  string
}

func (a *App) EditComment(ctx context.Context, id ID, version int, content []Part) (Comment, error) {
	return a.changeComment(ctx, id, changeComment{action: "comment.edited", version: version, content: content})
}
func (a *App) DeleteComment(ctx context.Context, id ID, version int) (Comment, error) {
	return a.changeComment(ctx, id, changeComment{action: "comment.deleted", version: version})
}
func (a *App) React(ctx context.Context, id ID, symbol string, add bool) (Comment, error) {
	action := "comment.reacted"
	if !add {
		action = "comment.unreacted"
	}
	return a.changeComment(ctx, id, changeComment{action: action, symbol: symbol})
}
func (a *App) Pin(ctx context.Context, id ID, pinned bool) (Comment, error) {
	action := "thread.pinned"
	if !pinned {
		action = "thread.unpinned"
	}
	return a.changeComment(ctx, id, changeComment{action: action})
}
func (a *App) Resolve(ctx context.Context, id ID, resolved bool) (Comment, error) {
	action := "thread.resolved"
	if !resolved {
		action = "thread.reopened"
	}
	return a.changeComment(ctx, id, changeComment{action: action})
}

func (a *App) changeComment(ctx context.Context, id ID, in changeComment) (Comment, error) {
	var out Comment
	err := a.run(ctx, func(s session) error {
		c, _, err := s.lockThread(ctx, id)
		if err != nil {
			return err
		}
		_, pl, err := s.discussion(ctx, c.Scope, false)
		if err != nil {
			return err
		}
		out = c
		if strings.HasPrefix(in.action, "thread.") && c.Parent != "" {
			return ErrComment
		}
		if c.Deleted && !strings.HasPrefix(in.action, "thread.") {
			return ErrMissing
		}
		switch in.action {
		case "comment.reacted", "comment.unreacted":
			if strings.TrimSpace(in.symbol) == "" || utf8.RuneCountInString(in.symbol) > 32 {
				return ErrComment
			}
			sql := "INSERT INTO flow.reactions(comment,actor,symbol) VALUES($1,$2,$3) ON CONFLICT DO NOTHING"
			if in.action == "comment.unreacted" {
				sql = "DELETE FROM flow.reactions WHERE comment=$1 AND actor=$2 AND symbol=$3"
			}
			tag, err := s.Exec(ctx, sql, id, s.actor, in.symbol)
			if err != nil || tag.RowsAffected() == 0 {
				return err
			}
		default:
			if c.Actor != s.actor && s.access != nil {
				return ErrDenied
			}
			switch in.action {
			case "comment.edited", "comment.deleted":
				if in.version != c.Version {
					return ErrConflict
				}
				if in.action == "comment.deleted" {
					c.Content = []Part{}
					c.Deleted = true
					if _, err = s.Exec(ctx, "DELETE FROM flow.reactions WHERE comment=$1", id); err != nil {
						return err
					}
				} else {
					if err = s.parts(ctx, in.content); err != nil {
						return err
					}
					c.Content = in.content
				}
				if err = s.media(ctx, c, pl, out.Content); err != nil {
					return err
				}
			case "thread.pinned", "thread.unpinned":
				c.Pinned = in.action == "thread.pinned"
				if c.Pinned == out.Pinned {
					return nil
				}
			case "thread.resolved", "thread.reopened":
				c.Resolved = in.action == "thread.resolved"
				if c.Resolved == out.Resolved {
					return nil
				}
			}
			if _, err = s.Exec(ctx, `UPDATE flow.comments SET content=$2,deleted=$3,pinned=$4,resolved=$5,version=version+1 WHERE id=$1`, id, c.Content, c.Deleted, c.Pinned, c.Resolved); err != nil {
				return err
			}
		}
		out, err = s.comment(ctx, id)
		if err != nil {
			return err
		}
		return s.logComment(ctx, out, pl, in.action)
	})
	if err != nil {
		return Comment{}, err
	}
	return out, nil
}
