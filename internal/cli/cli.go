// Package cli adapts the config compiler and migration runner to Cobra.
package cli

import (
	"context"
	"encoding/json"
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

var version = "dev"

func New() *cobra.Command {
	var file string
	root := &cobra.Command{Use: "flow", Version: version, Short: "Compile and migrate Flow workflows", SilenceUsage: true, SilenceErrors: true}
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
		{"plan", "Preview changes without writes", false},
		{"apply", "Recheck and commit changes atomically", true},
	} {
		var path string
		command := &cobra.Command{Use: action.name, Short: action.description, Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
			d, err := config.Load(file)
			if err != nil {
				return err
			}
			var transition *config.Migration
			if cmd.Flags().Changed("migration") {
				parsed, err := config.LoadMigration(path)
				if err != nil {
					return err
				}
				transition = &parsed
			}
			ctx := cmd.Context()
			conn, err := migrationConn(ctx)
			if err != nil {
				return err
			}
			defer conn.Close(ctx)
			plan, err := migration.RunWith(ctx, conn, d, action.apply, transition)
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
		}}
		command.Flags().StringVar(&path, "migration", "", "explicit YAML transition from an installed configuration revision")
		migrate.AddCommand(command)
	}
	migrate.AddCommand(&cobra.Command{Use: "status", Short: "Show installed engine and configuration revisions as JSON", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		conn, err := migrationConn(ctx)
		if err != nil {
			return err
		}
		defer conn.Close(ctx)
		state, err := migration.Status(ctx, conn)
		if err != nil {
			return err
		}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(state)
	}})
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

func migrationConn(ctx context.Context) (*pgx.Conn, error) {
	if _, set := os.LookupEnv("FLOW_API_KEY"); set {
		return nil, flow.ErrDenied
	}
	url := os.Getenv("FLOW_DATABASE_URL")
	if url == "" {
		return nil, errors.New("set FLOW_DATABASE_URL to a dedicated PostgreSQL 18 database")
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return nil, errors.New("could not connect to PostgreSQL, check FLOW_DATABASE_URL and server availability")
	}
	return conn, nil
}
