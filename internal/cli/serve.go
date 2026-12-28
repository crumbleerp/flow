package cli

import (
	"errors"
	"net"
	"os"

	"github.com/crumbleerp/flow"
	"github.com/crumbleerp/flow/internal/server"
	"github.com/spf13/cobra"
)

func serve() *cobra.Command {
	var addr string
	cmd := &cobra.Command{Use: "serve", Short: "Serve authenticated GraphQL POST requests at /graphql", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		if _, set := os.LookupEnv("FLOW_API_KEY"); set {
			return errors.New("unset FLOW_API_KEY for serve, clients supply their own keys")
		}
		ctx := cmd.Context()
		host, closeHost, err := open(ctx)
		if err != nil {
			return err
		}
		defer closeHost()
		if _, err = host.Catalog(ctx); err != nil {
			if errors.Is(err, flow.ErrMigration) {
				return err
			}
			return errors.New("could not read the active Flow configuration")
		}
		listener, err := net.Listen("tcp", addr)
		if err != nil {
			return err
		}
		cmd.PrintErrf("Flow listening at http://%s/graphql\n", listener.Addr())
		return server.Serve(ctx, listener, host)
	}}
	cmd.Flags().StringVar(&addr, "listen", "127.0.0.1:8080", "HTTP listen address")
	return cmd
}
