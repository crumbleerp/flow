package engine

import (
	"context"
	"slices"

	"github.com/crumbleerp/flow/schema"
)

// Catalog describes possible selections. Each operation still checks the
// current row, active configuration and key inside its transaction.
type Catalog struct {
	Relations []string
	Revision  int64
	Discuss   bool
	Admin     bool
	Events    bool
	Boards    map[string]Board
}

type Board struct {
	Schema             string
	Stages             []string
	Portals            bool
	Actions            map[string]bool
	View, Create, Edit map[string]schema.Field
}

func (a *App) Catalog(ctx context.Context) (Catalog, error) {
	var out Catalog
	err := a.run(ctx, func(s session) error {
		out = Catalog{Revision: s.revision, Admin: s.access == nil, Events: s.access == nil, Boards: map[string]Board{}}
		out.Discuss = out.Admin || len(s.chat) > 0
		out.Events = out.Events || len(s.chat) > 0
		for id, spec := range s.def.Boards {
			b := Board{Schema: spec.Schema, Actions: map[string]bool{}, View: map[string]schema.Field{}, Create: map[string]schema.Field{}, Edit: map[string]schema.Field{}}
			for _, stage := range spec.Stages {
				b.Stages = append(b.Stages, stage.ID)
				b.Portals = b.Portals || stage.Portals != nil
			}
			rules := s.access[id]
			if out.Admin {
				all := []string{"*"}
				rules = []rule{{Grant: schema.Grant{Allow: all}, Columns: schema.Columns{View: all, Edit: all}}}
			}
			for _, r := range rules {
				for _, action := range []string{"view", "create", "edit", "move", "attach", "link", "discuss", "files", "events"} {
					if permits(r.Allow, action) {
						b.Actions[action] = true
					}
				}
				for k, f := range s.def.Schemas[b.Schema].Fields {
					if permits(r.Allow, "view") && permits(r.View, k) {
						b.View[k] = f
					}
					if f.Managed || !permits(r.Edit, k) {
						continue
					}
					if permits(r.Allow, "create") {
						b.Create[k] = f
					}
					if permits(r.Allow, "edit") {
						b.Edit[k] = f
					}
				}
			}
			if b.Actions["view"] {
				out.Boards[id] = b
				out.Discuss = out.Discuss || b.Actions["discuss"]
				out.Events = out.Events || b.Actions["events"]
			}
		}
		if len(out.Boards) > 0 {
			for name, d := range s.def.Links() {
				out.Relations = append(out.Relations, name)
				if d.Inverse != "" {
					out.Relations = append(out.Relations, d.Inverse)
				}
			}
			slices.Sort(out.Relations)
		}
		return nil
	})
	return out, err
}

// Scoped restricts mutation results to this board, including shared fields.
func (r Records) Scoped() Records { r.scoped = true; return r }

func (r Records) project(p policy, rec Record) (Record, error) {
	if r.scoped {
		pl, ok := placement(rec, r.board)
		if !ok || !p.allows(r.board, "view", rec.Fields) {
			return Record{}, ErrMissing
		}
		rec.Placements = []Placement{pl}
	}
	return p.project(rec)
}

func (r Records) Get(ctx context.Context, id ID) (Record, error) {
	var out Record
	err := r.app.run(ctx, func(s session) error {
		rec, err := s.get(ctx, id)
		if err != nil {
			return err
		}
		out, err = r.Scoped().project(s.access, rec)
		return err
	})
	if err != nil {
		return Record{}, err
	}
	return out, nil
}
