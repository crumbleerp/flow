package testdb

import (
	"context"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5"
	"os"
	"testing"
)

func New(t *testing.T) func() *pgx.Conn {
	url := os.Getenv("FLOW_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set FLOW_TEST_DATABASE_URL to test PostgreSQL")
	}
	ctx := t.Context()
	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close(context.Background()) })
	var name string
	if err = admin.QueryRow(ctx, "SELECT 'flow_test_' || replace(uuidv7()::text,'-','')").Scan(&name); err != nil {
		t.Fatal(err)
	}
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
			t.Error(err)
		}
	})
	return func() *pgx.Conn {
		cfg := admin.Config().Copy()
		cfg.Database = name
		c, err := pgx.ConnectConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
}

func URL(c *pgx.Conn) string {
	cfg := c.Config()
	dsn := cfg.ConnString()
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, _ := url.Parse(dsn)
		u.Path = "/" + cfg.Database
		q := u.Query()
		q.Del("dbname")
		q.Del("database")
		u.RawQuery = q.Encode()
		return u.String()
	}
	return dsn + " dbname=" + cfg.Database
}
