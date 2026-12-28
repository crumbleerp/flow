package engine

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/crumbleerp/flow/expression"
	"github.com/crumbleerp/flow/schema"
	"github.com/jackc/pgx/v5"
)

type rule struct {
	schema.Grant
	schema.Columns
	test expression.Predicate
}
type policy map[string][]rule

// Hold the identity and both credentials until commit so revocation is
// serialized with the operation it protects.
func (s *session) authorize(ctx context.Context, digest []byte) error {
	if digest == nil {
		return nil
	}
	var assigned, scope []string
	var issuer, service string
	err := s.QueryRow(ctx, `SELECT i.id::text,i.roles,k.roles,coalesce(k.issuer::text,''),k.service
 FROM flow.keys k JOIN flow.identities i ON k.subject=i.id
 WHERE k.digest=$1 AND k.revoked IS NULL AND k.expires>clock_timestamp() FOR SHARE OF i,k`, digest).Scan(&s.actor, &assigned, &scope, &issuer, &service)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrKey
	}
	if err != nil {
		return err
	}
	var ceiling []string
	if issuer != "" {
		err = s.QueryRow(ctx, "SELECT roles FROM flow.keys WHERE id=$1 AND revoked IS NULL FOR SHARE", issuer).Scan(&ceiling)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrKey
		}
		if err != nil {
			return err
		}
	}
	s.access = policy{}
	s.service = service
	s.chat = map[string]bool{}
	seen := map[string]bool{}
	var add func(string) error
	add = func(id string) error {
		if seen[id] {
			return nil
		}
		seen[id] = true
		role, ok := s.def.Roles[id]
		if !ok {
			return ErrDenied
		}
		for _, scope := range role.Chat {
			if scope == "instance" || service != "" {
				s.chat[scope] = true
			}
		}
		for _, parent := range role.Extends {
			if err := add(parent); err != nil {
				return err
			}
		}
		for board, g := range role.Boards {
			key := s.def.Boards[board].Schema
			r := rule{Grant: g, Columns: role.Records[key]}
			if g.Where != "" {
				test, err := expression.CompileFor(g.Where, s.def.Schemas[key].Types(), s.actor)
				if err != nil {
					return err
				}
				r.test = test
			}
			s.access[board] = append(s.access[board], r)
		}
		return nil
	}
	for _, id := range scope {
		if !slices.Contains(assigned, id) || issuer != "" && (!slices.Contains(ceiling, id) || !s.allowed(service, id)) {
			continue
		}
		if id == "admin" && issuer == "" {
			s.access = nil
			return nil
		}
		if err := add(id); err != nil {
			return err
		}
	}
	return nil
}

func permits(list []string, key string) bool {
	return slices.Contains(list, "*") || slices.Contains(list, key)
}
func (r rule) matches(fields Fields) bool {
	if r.Where == "" {
		return true
	}
	ok, err := r.test.Match(fields)
	return err == nil && ok
}
func (p policy) allows(board, action string, fields Fields) bool {
	if p == nil {
		return true
	}
	for _, r := range p[board] {
		if permits(r.Allow, action) && r.matches(fields) {
			return true
		}
	}
	return false
}

// Match the same grant on both sides. Changing ownership cannot swap
// a qualifying grant for a different one halfway through a write.
func (p policy) write(board, action string, before, after, patch Fields) error {
	if p == nil {
		return nil
	}
	allowed := false
	writable := map[string]bool{}
	for _, r := range p[board] {
		if !permits(r.Allow, action) || before != nil && !r.matches(before) || after != nil && !r.matches(after) {
			continue
		}
		allowed = true
		for k := range patch {
			if permits(r.Edit, k) {
				writable[k] = true
			}
		}
	}
	if !allowed || len(writable) != len(patch) {
		return ErrDenied
	}
	return nil
}
func (p policy) edit(rec Record, after, patch Fields) error {
	if p == nil {
		return nil
	}
	for _, pl := range rec.Placements {
		if p.allows(pl.Board, "view", rec.Fields) && p.write(pl.Board, "edit", rec.Fields, after, patch) == nil {
			return nil
		}
	}
	return ErrDenied
}
func (p policy) project(rec Record) (Record, error) {
	if p == nil {
		return rec, nil
	}
	out := rec
	out.Placements = nil
	out.Fields = Fields{}
	for _, pl := range rec.Placements {
		if !p.allows(pl.Board, "view", rec.Fields) {
			continue
		}
		if pl.Review != nil {
			copy := *pl.Review
			copy.Branches = map[string]Branch{}
			for b, v := range pl.Review.Branches {
				if p.allows(b, "view", rec.Fields) {
					copy.Branches[b] = v
				}
			}
			pl.Review = &copy
		}
		out.Placements = append(out.Placements, pl)
		for _, r := range p[pl.Board] {
			if !permits(r.Allow, "view") || !r.matches(rec.Fields) {
				continue
			}
			for k, v := range rec.Fields {
				if permits(r.View, k) {
					out.Fields[k] = v
				}
			}
		}
	}
	if len(out.Placements) == 0 {
		return Record{}, ErrMissing
	}
	return out, nil
}

// Every field used to select or order a row must be visible on that row.
func (p policy) restrict(board string, keys []string, args []any) (string, []any, error) {
	if p == nil {
		return "", args, nil
	}
	var groups []string
	for _, key := range append([]string{""}, keys...) {
		var parts []string
		for _, r := range p[board] {
			if !permits(r.Allow, "view") || key != "" && !permits(r.View, key) {
				continue
			}
			if r.Where == "" {
				parts = append(parts, "TRUE")
				continue
			}
			sql, params, err := r.test.SQL("d", len(args))
			if err != nil {
				return "", nil, err
			}
			parts = append(parts, sql)
			args = append(args, params...)
		}
		if len(parts) == 0 {
			return "", nil, ErrDenied
		}
		groups = append(groups, "("+strings.Join(parts, " OR ")+")")
	}
	return " AND " + strings.Join(groups, " AND "), args, nil
}
