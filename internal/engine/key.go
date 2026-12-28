package engine

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrKey    = errors.New("invalid or inactive API key")
	ErrDenied = errors.New("permission denied")
)

type Issuer struct {
	Name     string
	Service  string
	Delegate []string
	Assign   bool
}

type Key struct {
	ID      ID         `json:"id"`
	Name    string     `json:"name"`
	Subject ID         `json:"subject,omitempty"`
	Service string     `json:"service,omitempty"`
	Roles   []string   `json:"roles"`
	Assign  bool       `json:"assign,omitempty"`
	Expires *time.Time `json:"expires,omitempty"`
	Revoked *time.Time `json:"revoked,omitempty"`
}
type Credential struct {
	Key    Key    `json:"key"`
	Secret string `json:"secret"`
}

func digest(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

// WithKey borrows the host pool. Only the original host owns its lifetime.
func (a *App) WithKey(secret string) *App {
	return &App{auth: a.auth, pool: a.pool, listeners: a.listeners, digest: digest(secret)}
}

const keyColumns = "id::text,name,coalesce(subject::text,''),service,roles,assign,expires,revoked"

func scanKey(row pgx.Row) (Key, error) {
	var k Key
	err := row.Scan(&k.ID, &k.Name, &k.Subject, &k.Service, &k.Roles, &k.Assign, &k.Expires, &k.Revoked)
	return k, err
}

func (s session) issue(ctx context.Context, k Key, issuer ID) (Credential, error) {
	secret := "flow_" + rand.Text()
	key, err := scanKey(s.QueryRow(ctx, `INSERT INTO flow.keys(digest,name,subject,issuer,service,roles,assign,expires)
 VALUES($1,$2,nullif($3,'')::uuid,nullif($4,'')::uuid,$5,$6,$7,$8) RETURNING `+keyColumns, digest(secret), k.Name, string(k.Subject), string(issuer), k.Service, k.Roles, k.Assign, k.Expires))
	if err != nil {
		return Credential{}, err
	}
	if issuer != "" {
		s.actor = string(issuer)
	}
	return Credential{key, secret}, s.audit(ctx, "key.created", key.ID, "", key.Roles)
}

func (a *App) CreateIssuer(ctx context.Context, in Issuer) (Credential, error) {
	var out Credential
	err := a.manage(ctx, func(s session) error {
		if strings.TrimSpace(in.Name) == "" || len(in.Delegate) == 0 {
			return ErrDenied
		}
		for i, r := range in.Delegate {
			if _, ok := s.def.Roles[r]; !ok || slices.Contains(in.Delegate[:i], r) || !s.allowed(in.Service, r) {
				return ErrDenied
			}
		}
		var err error
		out, err = s.issue(ctx, Key{Name: in.Name, Service: in.Service, Roles: in.Delegate, Assign: in.Assign}, "")
		return err
	})
	if err != nil {
		return Credential{}, err
	}
	return out, nil
}
func (s session) allowed(service, role string) bool {
	return service == "" || slices.Contains(s.def.Services[service].Roles, role)
}

func (a *App) Key(ctx context.Context, id ID) (Key, error) {
	var out Key
	err := a.manage(ctx, func(s session) error {
		var err error
		out, err = scanKey(s.QueryRow(ctx, "SELECT "+keyColumns+" FROM flow.keys WHERE id=$1", id))
		return err
	})
	return out, err
}

func (a *App) Rotate(ctx context.Context, id ID) (Credential, error) {
	secret := "flow_" + rand.Text()
	var key Key
	err := a.manage(ctx, func(s session) error {
		var err error
		key, err = scanKey(s.QueryRow(ctx, "UPDATE flow.keys SET digest=$2 WHERE id=$1 AND revoked IS NULL AND (expires IS NULL OR expires>clock_timestamp()) RETURNING "+keyColumns, id, digest(secret)))
		if err != nil {
			return err
		}
		return s.audit(ctx, "key.rotated", id, "", nil)
	})
	if err != nil {
		return Credential{}, err
	}
	return Credential{key, secret}, nil
}
func (a *App) Revoke(ctx context.Context, id ID) error {
	return a.manage(ctx, func(s session) error {
		tag, err := s.Exec(ctx, "UPDATE flow.keys SET revoked=clock_timestamp() WHERE id=$1 AND revoked IS NULL", id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			var exists bool
			if err = s.QueryRow(ctx, "SELECT EXISTS(SELECT FROM flow.keys WHERE id=$1)", id).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return ErrMissing
			}
			return nil
		}
		return s.audit(ctx, "key.revoked", id, "", nil)
	})
}
