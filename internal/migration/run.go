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
		var installed bool
		if err := tx.QueryRow(ctx, "SELECT to_regnamespace('flow') IS NOT NULL").Scan(&installed); err != nil {
			return err
		}
		var old schema.Definition
		if !installed {
			var busy bool
			if err := tx.QueryRow(ctx, "SELECT to_regnamespace('data') IS NOT NULL").Scan(&busy); err != nil {
				return err
			}
			if busy {
				return errors.New("data namespace already exists, use a dedicated database")
			}
			plan = append(plan, strings.TrimSpace(core), strings.TrimSpace(placements))
		} else {
			var version int
			if err := tx.QueryRow(ctx, "SELECT max(version) FROM flow.migrations").Scan(&version); err != nil {
				return err
			}
			if version == 1 {
				plan = append(plan, strings.TrimSpace(placements))
			} else if version != 2 {
				return fmt.Errorf("unsupported database version %d", version)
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
