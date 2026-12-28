package engine

import (
	"context"
	"errors"
	"mime"
	"strings"

	"github.com/crumbleerp/flow/internal/storage"
	"github.com/jackc/pgx/v5"
)

var ErrDisabled = errors.New("attachments disabled")

type Upload struct {
	Scope      Scope
	Name, Type string
	Size       int
}
type Ticket struct {
	ID  ID     `json:"id"`
	URL string `json:"url"`
}
type File struct {
	ID     ID     `json:"id"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Size   int    `json:"size"`
	Author string `json:"author"`
}
type ownedFile struct {
	File
	scope          Scope
	comment        ID
	ready, expired bool
}

func (s session) store() (*storage.Store, error) {
	if s.def.Storage == nil {
		return nil, ErrDisabled
	}
	if s.auth.Access == "" {
		return nil, storage.ErrUnavailable
	}
	return storage.New(s.def.Storage.S3, s.auth), nil
}

func (s session) owner(ctx context.Context, scope Scope, events bool) (ID, Placement, error) {
	if scope.Type != "card" {
		return s.discussion(ctx, scope, events)
	}
	r, err := s.get(ctx, ID(scope.ID))
	if err != nil {
		return "", Placement{}, err
	}
	for _, p := range r.Placements {
		if s.access.allows(p.Board, "view", r.Fields) && s.access.allows(p.Board, "files", r.Fields) && (!events || s.access.allows(p.Board, "events", r.Fields)) {
			return r.ID, Placement{}, nil
		}
	}
	return "", Placement{}, ErrMissing
}

func (a *App) Upload(ctx context.Context, in Upload) (Ticket, error) {
	var out Ticket
	err := a.run(ctx, func(s session) error {
		store, err := s.store()
		if err != nil {
			return err
		}
		media, params, err := mime.ParseMediaType(in.Type)
		if err != nil || len(params) > 0 || media != in.Type || !strings.Contains(media, "/") || len(media) > 128 || in.Size < 1 || in.Size > 100<<20 || strings.TrimSpace(in.Name) == "" || len(in.Name) > 255 || strings.ContainsAny(in.Name, "/\\\r\n\x00") {
			return storage.ErrInvalid
		}
		record, _, err := s.owner(ctx, in.Scope, false)
		if err != nil {
			return err
		}
		err = s.QueryRow(ctx, `INSERT INTO flow.files(storage,record,scope,target,author,name,media,size)
 VALUES($1,nullif($2,'')::uuid,$3,$4,$5,$6,$7,$8) RETURNING id::text`, s.def.Storage.S3, string(record), in.Scope.Type, in.Scope.ID, s.actor, in.Name, media, in.Size).Scan(&out.ID)
		if err != nil {
			return err
		}
		out.URL, err = store.Upload(ctx, string(out.ID), media, in.Size)
		return err
	})
	if err != nil {
		return Ticket{}, err
	}
	return out, nil
}

const fileColumns = "id::text,name,media,size,author"

func (s session) file(ctx context.Context, id ID) (ownedFile, error) {
	var f ownedFile
	err := s.QueryRow(ctx, "SELECT "+fileColumns+`,scope,target,coalesce(comment::text,''),ready IS NOT NULL,expires<=clock_timestamp()
 FROM flow.files WHERE id=$1 AND removed IS NULL AND NOT purged FOR UPDATE`, id).Scan(&f.ID, &f.Name, &f.Type, &f.Size, &f.Author, &f.scope.Type, &f.scope.ID, &f.comment, &f.ready, &f.expired)
	return f, err
}

func (a *App) Confirm(ctx context.Context, id ID) (File, error) {
	var out File
	err := a.run(ctx, func(s session) error {
		store, err := s.store()
		if err != nil {
			return err
		}
		f, err := s.file(ctx, id)
		if err != nil {
			return err
		}
		if f.Author != s.actor {
			return ErrMissing
		}
		_, pl, err := s.owner(ctx, f.scope, false)
		if err != nil {
			return err
		}
		out = f.File
		if f.ready {
			return nil
		}
		if f.expired {
			return storage.ErrInvalid
		}
		if err = store.Confirm(ctx, string(f.ID), f.Type, f.Size); err != nil {
			return err
		}
		tag, err := s.Exec(ctx, "UPDATE flow.files SET ready=clock_timestamp() WHERE id=$1 AND expires>clock_timestamp()", id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return storage.ErrInvalid
		}
		if f.scope.Type == "card" {
			return s.logFile(ctx, f, pl, "attachment.created")
		}
		return nil
	})
	if err != nil {
		return File{}, err
	}
	return out, nil
}

func (a *App) Files(ctx context.Context, record, after ID, limit int) ([]File, error) {
	if limit == 0 {
		limit = 100
	}
	if limit < 1 || limit > 1000 {
		return nil, storage.ErrInvalid
	}
	var out []File
	err := a.run(ctx, func(s session) error {
		if s.def.Storage == nil {
			return ErrDisabled
		}
		if _, _, err := s.owner(ctx, Scope{"card", string(record)}, false); err != nil {
			return err
		}
		rows, err := s.Query(ctx, "SELECT "+fileColumns+` FROM flow.files WHERE record=$1 AND scope='card' AND ready IS NOT NULL AND removed IS NULL
 AND ($2='' OR id>nullif($2,'')::uuid) ORDER BY id LIMIT $3`, record, string(after), limit)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[File])
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s session) visibleFile(ctx context.Context, id ID) (ownedFile, error) {
	if s.def.Storage == nil {
		return ownedFile{}, ErrDisabled
	}
	f, err := s.file(ctx, id)
	if err != nil {
		return ownedFile{}, err
	}
	if !f.ready || f.scope.Type != "card" && f.comment == "" {
		return ownedFile{}, ErrMissing
	}
	if _, _, err = s.owner(ctx, f.scope, false); err != nil {
		return ownedFile{}, err
	}
	return f, nil
}

func (a *App) File(ctx context.Context, id ID) (File, error) {
	var out File
	err := a.run(ctx, func(s session) error {
		f, err := s.visibleFile(ctx, id)
		if err != nil {
			return err
		}
		out = f.File
		return nil
	})
	if err != nil {
		return File{}, err
	}
	return out, nil
}

func (a *App) Download(ctx context.Context, id ID) (Ticket, error) {
	var out Ticket
	err := a.run(ctx, func(s session) error {
		store, err := s.store()
		if err != nil {
			return err
		}
		f, err := s.visibleFile(ctx, id)
		if err != nil {
			return err
		}
		out.ID = f.ID
		out.URL, err = store.Download(ctx, string(f.ID))
		return err
	})
	if err != nil {
		return Ticket{}, err
	}
	return out, nil
}

func (a *App) DeleteFile(ctx context.Context, id ID) error {
	return a.run(ctx, func(s session) error {
		if s.def.Storage == nil {
			return ErrDisabled
		}
		f, err := s.file(ctx, id)
		if err != nil {
			return err
		}
		if !f.ready || f.scope.Type != "card" {
			return ErrMissing
		}
		_, pl, err := s.owner(ctx, f.scope, false)
		if err != nil {
			return err
		}
		if f.Author != s.actor && s.access != nil {
			return ErrDenied
		}
		return s.detachFile(ctx, f, pl)
	})
}

func (s session) detachFile(ctx context.Context, f ownedFile, pl Placement) error {
	if _, err := s.Exec(ctx, "UPDATE flow.files SET removed=clock_timestamp() WHERE id=$1", f.ID); err != nil {
		return err
	}
	return s.logFile(ctx, f, pl, "attachment.deleted")
}

func (s session) logFile(ctx context.Context, f ownedFile, pl Placement, name string) error {
	changes := Fields{"scope": f.scope.Type, "target": f.scope.ID}
	var op ID
	if err := s.QueryRow(ctx, "INSERT INTO flow.history(attachment,actor,changes) VALUES($1,$2,$3) RETURNING id::text", f.ID, s.actor, changes).Scan(&op); err != nil {
		return err
	}
	s.run = &portalRun{}
	s.emit(pl, "", name)
	return s.publish(ctx, op, changes, nil)
}
