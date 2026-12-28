package engine

import (
	"context"
	"github.com/crumbleerp/flow/internal/storage"
	"strings"
)

// The message write and all ownership changes share one transaction.
func (s session) media(ctx context.Context, c Comment, pl Placement, previous []Part) error {
	seen := map[ID]bool{}
	for _, p := range c.Content {
		if p.Attachment == "" {
			continue
		}
		f, err := s.file(ctx, p.Attachment)
		if err != nil {
			return err
		}
		if f.ID != p.Attachment || seen[f.ID] || !f.ready || f.scope != c.Scope || f.comment != "" && f.comment != c.ID {
			return storage.ErrInvalid
		}
		if p.Type != "file" && !strings.HasPrefix(f.Type, p.Type+"/") {
			return storage.ErrInvalid
		}
		seen[f.ID] = true
		if f.comment == c.ID {
			continue
		}
		if f.Author != s.actor {
			return ErrDenied
		}
		if _, err = s.Exec(ctx, "UPDATE flow.files SET comment=$1 WHERE id=$2", c.ID, f.ID); err != nil {
			return err
		}
		if err = s.logFile(ctx, f, pl, "attachment.created"); err != nil {
			return err
		}
	}
	for _, p := range previous {
		if p.Attachment == "" || seen[p.Attachment] {
			continue
		}
		f, err := s.file(ctx, p.Attachment)
		if err != nil {
			return err
		}
		if f.comment != c.ID {
			return storage.ErrInvalid
		}
		if err = s.detachFile(ctx, f, pl); err != nil {
			return err
		}
	}
	return nil
}
