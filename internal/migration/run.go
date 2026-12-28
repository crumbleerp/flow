// Package migration plans and applies additive changes to a dedicated Flow database.
package migration

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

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

const Version = 9

func same[T any](a, b T) bool {
	x, err := json.Marshal(a)
	y, other := json.Marshal(b)
	return err == nil && other == nil && bytes.Equal(x, y)
}

// Run recomputes the plan in the same transaction that will execute it.
func Run(ctx context.Context, conn *pgx.Conn, d schema.Definition, apply bool) ([]string, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return nil, err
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
		if !installed {
			if busy {
				return errors.New("data namespace already exists, use a dedicated database")
			}
			plan = append(plan, strings.TrimSpace(core), strings.TrimSpace(placements), strings.TrimSpace(portals), strings.TrimSpace(events), strings.TrimSpace(identity), strings.TrimSpace(audit), strings.TrimSpace(relations), strings.TrimSpace(comments), strings.TrimSpace(files))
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
			if err := tx.QueryRow(ctx, "SELECT definition FROM flow.revisions ORDER BY revision DESC LIMIT 1").Scan(&saved); err != nil {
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
				return nil
			}
		}
		ddl, err := changes(old, d)
		if err != nil {
			return err
		}
		plan = append(plan, ddl...)
		statements := plan
		save := !same(old, d)
		if save {
			plan = append(plan, "Save configuration revision")
		}
		if !apply {
			return nil
		}
		for _, sql := range statements {
			if _, err := tx.Exec(ctx, sql); err != nil {
				return err
			}
		}
		if !save {
			return nil
		}
		_, err = tx.Exec(ctx, "INSERT INTO flow.revisions (definition) VALUES ($1)", raw)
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
