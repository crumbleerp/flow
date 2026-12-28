// Package migration plans and applies configuration changes to a dedicated Flow database.
package migration

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/schema"
	"github.com/jackc/pgx/v5"
)

//go:embed core.sql
var core string

//go:embed placements.sql
var placements string

//go:embed portals.sql
var portals string

//go:embed events.sql
var events string

//go:embed identity.sql
var identity string

//go:embed audit.sql
var audit string

//go:embed relations.sql
var relations string

//go:embed comments.sql
var comments string

//go:embed files.sql
var files string

//go:embed transition.sql
var auditTransition string

//go:embed revisions.sql
var revisions string

const Version = 10

func same[T any](a, b T) bool {
	x, err := json.Marshal(a)
	y, other := json.Marshal(b)
	return err == nil && other == nil && bytes.Equal(x, y)
}

// Run recomputes the plan in the same transaction that will execute it.
func Run(ctx context.Context, conn *pgx.Conn, d schema.Definition, apply bool) ([]string, error) {
	return RunWith(ctx, conn, d, apply, nil)
}

// RunWith checks an explicit transition against the installed configuration.
func RunWith(ctx context.Context, conn *pgx.Conn, d schema.Definition, apply bool, m *config.Migration) ([]string, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	var fingerprint []byte
	if m != nil {
		data, err := json.Marshal(m)
		if err != nil {
			return nil, err
		}
		hash := sha256.Sum256(data)
		fingerprint = hash[:]
	}
	opts := pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead}
	if apply {
		opts = pgx.TxOptions{IsoLevel: pgx.ReadCommitted}
	}
	var plan []string
	err = pgx.BeginTxFunc(ctx, conn, opts, func(tx pgx.Tx) error {
		if apply {
			// Take the lock before reading the active revision. A waiting writer must see the prior commit.
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(1936486246)"); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, "SET LOCAL standard_conforming_strings = on"); err != nil {
			return err
		}
		var installed, busy bool
		if err := tx.QueryRow(ctx, `SELECT
  EXISTS(SELECT 1 FROM pg_catalog.pg_namespace WHERE nspname='flow'),
  EXISTS(SELECT 1 FROM pg_catalog.pg_namespace WHERE nspname='data')`).Scan(&installed, &busy); err != nil {
			return err
		}
		var old schema.Definition
		var revision int64
		if !installed {
			if busy {
				return errors.New("data namespace already exists, use a dedicated database")
			}
			plan = append(plan, strings.TrimSpace(core), strings.TrimSpace(placements), strings.TrimSpace(portals), strings.TrimSpace(events), strings.TrimSpace(identity), strings.TrimSpace(audit), strings.TrimSpace(relations), strings.TrimSpace(comments), strings.TrimSpace(files), strings.TrimSpace(revisions))
		} else {
			var version int
			if err := tx.QueryRow(ctx, "SELECT max(version) FROM flow.migrations").Scan(&version); err != nil {
				return err
			}
			if version == 1 {
				plan = append(plan, strings.TrimSpace(placements))
			}
			if version < 1 || version > Version {
				return fmt.Errorf("unsupported database version %d", version)
			}
			if version < 3 {
				plan = append(plan, strings.TrimSpace(portals))
			}
			if version < 4 {
				plan = append(plan, strings.TrimSpace(events))
			}
			if version < 5 {
				plan = append(plan, strings.TrimSpace(identity))
			} else if err := dependencies(ctx, tx, d); err != nil {
				return err
			}
			if version < 6 {
				plan = append(plan, strings.TrimSpace(audit))
			}
			if version < 7 {
				plan = append(plan, strings.TrimSpace(relations))
			}
			if version < 8 {
				plan = append(plan, strings.TrimSpace(comments))
			}
			if version < 9 {
				plan = append(plan, strings.TrimSpace(files))
			} else if d.Storage != nil {
				var mismatch bool
				if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM flow.files WHERE NOT purged AND storage<>$1::jsonb)", d.Storage.S3).Scan(&mismatch); err != nil {
					return err
				}
				if mismatch {
					return errors.New("storage.s3: migrate existing objects before changing the storage location")
				}
			}
			if version < 10 {
				plan = append(plan, strings.TrimSpace(revisions))
			}
			if version >= 8 {
				rows, err := tx.Query(ctx, "SELECT DISTINCT target FROM flow.comments WHERE scope='service'")
				if err != nil {
					return err
				}
				services, err := pgx.CollectRows(rows, pgx.RowTo[string])
				if err != nil {
					return err
				}
				for _, id := range services {
					if _, ok := d.Services[id]; !ok {
						return fmt.Errorf("services.%s: still referenced by discussions", id)
					}
				}
			}
			var saved []byte
			if err := tx.QueryRow(ctx, "SELECT revision,definition FROM flow.revisions ORDER BY revision DESC LIMIT 1").Scan(&revision, &saved); err != nil {
				return err
			}
			dec := json.NewDecoder(bytes.NewReader(saved))
			dec.UseNumber()
			dec.DisallowUnknownFields()
			if err := dec.Decode(&old); err != nil {
				return err
			}
			if old.Version != d.Version {
				return errors.New("incompatible configuration version")
			}
			if same(old, d) && len(plan) == 0 {
				if m == nil {
					return nil
				}
				var applied []byte
				if err := tx.QueryRow(ctx, "SELECT transition FROM flow.revisions WHERE revision=$1", revision).Scan(&applied); err != nil {
					return err
				}
				if bytes.Equal(applied, fingerprint) {
					return nil
				}
			}
		}
		save := m != nil || !same(old, d)
		system := plan
		tr := transition{old: old, next: d}
		if m != nil {
			if !installed || len(plan) != 0 {
				return errors.New("install or upgrade the engine before applying a transition")
			}
			if int64(m.From) != revision || len(m.Migrations) == 0 {
				return fmt.Errorf("expected migration from revision %d with at least one step", revision)
			}
			if err := tr.compile(*m); err != nil {
				return err
			}
			if err := tr.pending(ctx, tx); err != nil {
				return err
			}
			plan = tr.labels
		}
		ddl, err := changes(old, d)
		if err != nil {
			return err
		}
		plan = append(plan, ddl...)
		if save {
			plan = append(plan, "Save configuration revision")
		}
		if !apply {
			return nil
		}
		if m != nil {
			if _, err := tx.Exec(ctx, "CREATE TEMP TABLE flow_changes(seq bigint GENERATED ALWAYS AS IDENTITY,record uuid,change jsonb) ON COMMIT DROP"); err != nil {
				return err
			}
			for _, step := range tr.steps {
				if _, err := tx.Exec(ctx, step.sql, step.args...); err != nil {
					return err
				}
			}
		}
		for _, sql := range append(system, ddl...) {
			if _, err := tx.Exec(ctx, sql); err != nil {
				return err
			}
		}
		if !save {
			return nil
		}
		var target int64
		err = tx.QueryRow(ctx, "INSERT INTO flow.revisions (definition,transition) VALUES ($1,$2) RETURNING revision", raw, fingerprint).Scan(&target)
		if err == nil && m != nil {
			if _, err := tx.Exec(ctx, auditTransition, revision, target); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, "NOTIFY flow_events")
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("migration: %w", err)
	}
	return plan, nil
}

func dependencies(ctx context.Context, tx pgx.Tx, d schema.Definition) error {
	rows, err := tx.Query(ctx, `SELECT DISTINCT service,role FROM (
 SELECT service,unnest(roles) AS role FROM flow.keys k WHERE revoked IS NULL AND (expires IS NULL OR expires>now())
 AND (issuer IS NULL OR EXISTS(SELECT FROM flow.keys i WHERE i.id=k.issuer AND i.revoked IS NULL))
 UNION SELECT '',unnest(roles) FROM flow.identities
 ) refs ORDER BY service,role`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var service, role string
		if err := rows.Scan(&service, &role); err != nil {
			return err
		}
		if _, ok := d.Roles[role]; !ok && role != "admin" {
			return fmt.Errorf("roles.%s: still assigned to an identity or key", role)
		}
		if service != "" {
			if _, ok := d.Services[service]; !ok {
				return fmt.Errorf("services.%s: revoke dependent keys first", service)
			}
		}
	}
	return rows.Err()
}

type State struct {
	Engine   int   `json:"engine"`
	Revision int64 `json:"revision"`
}

// Status reports zeroes before the first installation.
func Status(ctx context.Context, conn *pgx.Conn) (State, error) {
	var state State
	var installed bool
	if err := conn.QueryRow(ctx, "SELECT to_regnamespace('flow') IS NOT NULL").Scan(&installed); err != nil || !installed {
		return state, err
	}
	err := conn.QueryRow(ctx, "SELECT (SELECT max(version) FROM flow.migrations),(SELECT max(revision) FROM flow.revisions)").Scan(&state.Engine, &state.Revision)
	return state, err
}
