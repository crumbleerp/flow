// Package cli adapts the config compiler and migration runner to Cobra.
package cli

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/crumbleerp/flow"
	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/internal/migration"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/spf13/cobra"
)

func New() *cobra.Command {
	var file string
	root := &cobra.Command{Use: "flow", Short: "Compile and migrate Flow workflows", SilenceUsage: true, SilenceErrors: true}
	root.SetOut(os.Stdout)
	root.SetErr(os.Stderr)
	root.CompletionOptions.DisableDefaultCmd = true
	root.PersistentFlags().StringVarP(&file, "config", "c", "flow.yaml", "root YAML file")
	root.AddCommand(&cobra.Command{Use: "validate", Short: "Check YAML definitions without a database", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		d, err := config.Load(file)
		if err != nil {
			return err
		}
		cmd.Printf("Valid configuration (version %d, schemas: %d, boards: %d)\n", d.Version, len(d.Schemas), len(d.Boards))
		return nil
	}})
	migrate := &cobra.Command{Use: "migrate", Short: "Manage PostgreSQL revisions using FLOW_DATABASE_URL"}
	for _, action := range []struct {
		name, description string
		apply             bool
	}{
		{"plan", "Preview additive changes without writes", false},
		{"apply", "Recheck and commit changes atomically", true},
	} {
		migrate.AddCommand(&cobra.Command{Use: action.name, Short: action.description, Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
			d, err := config.Load(file)
			if err != nil {
				return err
			}
			if _, set := os.LookupEnv("FLOW_API_KEY"); set {
				return flow.ErrDenied
			}
			url := os.Getenv("FLOW_DATABASE_URL")
			if url == "" {
				return errors.New("set FLOW_DATABASE_URL to a dedicated PostgreSQL 18 database")
			}
			ctx := cmd.Context()
			conn, err := pgx.Connect(ctx, url)
			if err != nil {
				return errors.New("could not connect to PostgreSQL, check FLOW_DATABASE_URL and server availability")
			}
			defer conn.Close(ctx)
			plan, err := migration.Run(ctx, conn, d, action.apply)
			if err != nil {
				var pg *pgconn.PgError
				if errors.As(err, &pg) {
					return fmt.Errorf("migration failed (SQLSTATE %s): %s", pg.Code, pg.Message)
				}
				return err
			}
			if len(plan) == 0 {
				cmd.Println("No changes")
				return nil
			}
			for _, step := range plan {
				cmd.Println(step)
			}
			if action.apply {
				cmd.Println("Migration applied")
			}
			return nil
		}})
	}
	root.AddCommand(serve(), migrate, records(), relations(), comments(), files(), events(), keys(), identities())
	return root
}

func open(ctx context.Context) (*flow.App, func(), error) {
	url := os.Getenv("FLOW_DATABASE_URL")
	if url == "" {
		return nil, nil, errors.New("set FLOW_DATABASE_URL to a migrated Flow database")
	}
	host, err := flow.OpenWithStorage(ctx, url, flow.Credentials{Access: os.Getenv("FLOW_S3_ACCESS_KEY"), Secret: os.Getenv("FLOW_S3_SECRET_KEY"), Token: os.Getenv("FLOW_S3_SESSION_TOKEN")})
	if err != nil {
		return nil, nil, err
	}
	if key, set := os.LookupEnv("FLOW_API_KEY"); set {
		return host.WithKey(key), host.Close, nil
	}
	return host, host.Close, nil
}
