// Package engine provides embedded access to a migrated Flow database.
package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/crumbleerp/flow/event"
	"github.com/crumbleerp/flow/internal/migration"
	"github.com/crumbleerp/flow/internal/storage"
	"github.com/crumbleerp/flow/schema"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ID = event.ID
type Fields map[string]any
type Record struct {
	ID         ID          `json:"id"`
	Schema     string      `json:"schema"`
	Version    int64       `json:"version"`
	Fields     Fields      `json:"fields"`
	Placements []Placement `json:"placements"`
}
type Placement struct {
	Review   *Review `json:"review,omitempty"`
	ID       ID      `json:"id"`
	Board    string  `json:"board"`
	Stage    string  `json:"stage"`
	Position string  `json:"position"`
}

type App struct {
	auth      storage.Credentials
	pool      *pgxpool.Pool
	listeners *listeners
	digest    []byte
}
type Records struct {
	app    *App
	board  string
	scoped bool
}

var (
	ErrReference = errors.New("invalid identifier or reference")
	ErrMissing   = errors.New("record or placement not found")
	ErrConflict  = errors.New("conflicting record or position")
	ErrEntry     = errors.New("stage entry denied")
	ErrBoard     = errors.New("unknown board")
	ErrMigration = errors.New("apply migrations before accessing records")
)

// Open connects a trusted application to Flow. It never applies migrations.
func Open(ctx context.Context, url string) (*App, error) {
	return OpenWithStorage(ctx, url, storage.Credentials{})
}
func OpenWithStorage(ctx context.Context, url string, auth storage.Credentials) (*App, error) {
	if (auth.Access == "") != (auth.Secret == "") || auth.Access == "" && auth.Token != "" {
		return nil, errors.New("incomplete S3 credentials")
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, errors.New("invalid database configuration")
	}
	if err = pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, errors.New("could not connect to PostgreSQL")
	}
	return &App{auth: auth, pool: pool, listeners: &listeners{active: map[*Subscription]struct{}{}}}, nil
}
func (a *App) Records(board string) Records { return Records{app: a, board: board} }

type session struct {
	pgx.Tx
	def      schema.Definition
	actor    string
	now      time.Time
	revision int64
	run      *portalRun
	access   policy
	chat     map[string]bool
	service  string
	auth     storage.Credentials
}

func (a *App) manage(ctx context.Context, fn func(session) error) error {
	if a.digest != nil {
		return ErrDenied
	}
	return a.transaction(ctx, fn)
}
func (a *App) run(ctx context.Context, fn func(session) error) error {
	return a.transaction(ctx, func(s session) error {
		if err := s.authorize(ctx, a.digest); err != nil {
			return err
		}
		return fn(s)
	})
}
func (a *App) transaction(ctx context.Context, fn func(session) error) error {
	err := pgx.BeginTxFunc(ctx, a.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		// Share the migration lock so the definition and its physical tables cannot diverge.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(1936486246)"); err != nil {
			return err
		}
		var raw []byte
		var actor string
		var now time.Time
		var revision int64
		err := tx.QueryRow(ctx, "SELECT definition,current_user,now(),revision FROM flow.revisions WHERE (SELECT max(version) FROM flow.migrations)=$1 ORDER BY revision DESC LIMIT 1", migration.Version).Scan(&raw, &actor, &now, &revision)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrMigration
		}
		if err != nil {
			return err
		}
		var d schema.Definition
		if err := decode(raw, &d); err != nil {
			return err
		}
		return fn(session{Tx: tx, def: d, actor: actor, now: now, revision: revision, run: &portalRun{}, auth: a.auth})
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505", "40001", "40P01":
			return ErrConflict
		case "42P01", "3F000":
			return ErrMigration
		case "22P02", "23503":
			return ErrReference
		}
		return fmt.Errorf("database operation failed (SQLSTATE %s)", pg.Code)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrMissing
	}
	return err
}
func decode(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	return dec.Decode(v)
}
