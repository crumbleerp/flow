package engine

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type Login struct {
	External string
	Profile  Fields
	Assign   []string
	Scope    []string
	TTL      time.Duration
}
type Identity struct {
	ID       ID       `json:"id"`
	External string   `json:"external"`
	Profile  Fields   `json:"profile"`
	Roles    []string `json:"roles"`
}

func (in Login) validate() error {
	if strings.TrimSpace(in.External) == "" || len(in.External) > 512 {
		return errors.New("expected external subject up to 512 bytes")
	}
	for k, v := range in.Profile {
		if k != "name" && k != "avatar" && k != "metadata" {
			return errors.New("unknown profile field")
		}
		if v == nil {
			continue
		}
		if k == "metadata" {
			switch v.(type) {
			case Fields, map[string]any:
				continue
			}
			return errors.New("expected metadata object")
		}
		value, ok := v.(string)
		if !ok || strings.TrimSpace(value) == "" {
			return errors.New("expected nonempty profile string")
		}
		if k == "avatar" {
			u, err := url.Parse(value)
			if err != nil || u.Hostname() == "" || u.Scheme != "https" && u.Scheme != "http" {
				return errors.New("expected HTTP avatar URL")
			}
		}
	}
	return nil
}

func (a *App) issuer(ctx context.Context, s session) (Key, error) {
	key, err := scanKey(s.QueryRow(ctx, "SELECT "+keyColumns+" FROM flow.keys WHERE digest=$1 AND subject IS NULL AND revoked IS NULL FOR SHARE", a.digest))
	if errors.Is(err, pgx.ErrNoRows) {
		return Key{}, ErrKey
	}
	return key, err
}

// IssuerRevision authenticates the issuer-only GraphQL schema. Login rechecks the key.
func (a *App) IssuerRevision(ctx context.Context) (int64, error) {
	var revision int64
	err := a.transaction(ctx, func(s session) error {
		if _, err := a.issuer(ctx, s); err != nil {
			return err
		}
		revision = s.revision
		return nil
	})
	return revision, err
}

func (a *App) Login(ctx context.Context, in Login) (Credential, error) {
	var out Credential
	if err := in.validate(); err != nil {
		return out, err
	}
	err := a.transaction(ctx, func(s session) error {
		var issuer Key
		if a.digest != nil {
			var err error
			issuer, err = a.issuer(ctx, s)
			if err != nil {
				return err
			}
		}
		permitted := func(r string) bool {
			return issuer.ID == "" || slices.Contains(issuer.Roles, r) && s.allowed(issuer.Service, r)
		}
		service := s.def.Services[issuer.Service]
		maxTTL := 24 * time.Hour
		if service.TTL != "" {
			ttl, _ := time.ParseDuration(service.TTL)
			maxTTL = min(maxTTL, ttl)
		}
		ttl := in.TTL
		if ttl == 0 {
			ttl = maxTTL
		}
		if ttl < time.Second || ttl > maxTTL {
			return errors.New("invalid session lifetime")
		}
		initial := []string{}
		if service.Default != "" && permitted(service.Default) {
			initial = append(initial, service.Default)
		}
		if in.Profile == nil {
			in.Profile = Fields{}
		}
		clear := []string{}
		for key, v := range in.Profile {
			if v == nil {
				clear = append(clear, key)
			}
		}
		var id ID
		var roles []string
		err := s.QueryRow(ctx, `INSERT INTO flow.identities(namespace,external,profile,roles)
  VALUES($1,$2,($3::jsonb - $5::text[]),$4)
  ON CONFLICT(namespace,external) DO UPDATE SET profile=((flow.identities.profile || $3::jsonb) - $5::text[])
  RETURNING id::text,roles`, string(issuer.ID), in.External, in.Profile, initial, clear).Scan(&id, &roles)
		if err != nil {
			return err
		}
		assigned := false
		for _, r := range in.Assign {
			_, known := s.def.Roles[r]
			if !known && r != "admin" || issuer.ID != "" && !issuer.Assign || !permitted(r) {
				return ErrDenied
			}
			if !slices.Contains(roles, r) {
				assigned = true
				roles = append(roles, r)
			}
		}
		if assigned {
			if _, err = s.Exec(ctx, "UPDATE flow.identities SET roles=$2 WHERE id=$1", id, roles); err != nil {
				return err
			}
		}
		scope := []string{}
		if in.Scope == nil {
			for _, r := range roles {
				if permitted(r) {
					scope = append(scope, r)
				}
			}
		} else {
			for _, r := range in.Scope {
				if !permitted(r) || !slices.Contains(roles, r) || slices.Contains(scope, r) {
					return ErrDenied
				}
				scope = append(scope, r)
			}
		}
		expires := s.now.Add(ttl)
		out, err = s.issue(ctx, Key{Name: "session", Service: issuer.Service, Subject: id, Roles: scope, Expires: &expires}, issuer.ID)
		if err != nil || !assigned {
			return err
		}
		if issuer.ID != "" {
			s.actor = string(issuer.ID)
		}
		return s.audit(ctx, "identity.granted", "", id, roles)
	})
	if err != nil {
		return Credential{}, err
	}
	return out, nil
}

func (a *App) Grant(ctx context.Context, id ID, roles []string) error {
	return a.manage(ctx, func(s session) error {
		for i, r := range roles {
			if _, ok := s.def.Roles[r]; !ok && r != "admin" || slices.Contains(roles[:i], r) {
				return ErrDenied
			}
		}
		if roles == nil {
			roles = []string{}
		}
		tag, err := s.Exec(ctx, "UPDATE flow.identities SET roles=$2 WHERE id=$1", id, roles)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrMissing
		}
		return s.audit(ctx, "identity.granted", "", id, roles)
	})
}

func (a *App) Identity(ctx context.Context, id ID) (Identity, error) {
	var out Identity
	err := a.manage(ctx, func(s session) error {
		return s.QueryRow(ctx, "SELECT id::text,external,profile,roles FROM flow.identities WHERE id=$1", id).Scan(&out.ID, &out.External, &out.Profile, &out.Roles)
	})
	return out, err
}
