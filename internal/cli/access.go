package cli

import (
	"context"
	"errors"

	"github.com/crumbleerp/flow"
	"github.com/spf13/cobra"
)

func keys() *cobra.Command {
	group := &cobra.Command{Use: "keys", Short: "Manage issuer and session keys as the database host"}
	var in flow.Issuer
	create := operation("create", "Provision an issuer and print its secret once", cobra.NoArgs, func(ctx context.Context, a *flow.App, _ string) (any, error) {
		return a.CreateIssuer(ctx, in)
	})
	flags := create.Flags()
	flags.StringVar(&in.Name, "name", "", "issuer label (required)")
	flags.StringVar(&in.Service, "service", "", "optional service profile")
	flags.StringSliceVar(&in.Delegate, "delegate", nil, "allowed custom roles (required)")
	flags.BoolVar(&in.Assign, "assign", false, "allow persistent assignment of delegated roles")
	group.AddCommand(create,
		command("get ID", "Read key metadata", func(ctx context.Context, a *flow.App, id string) (any, error) { return a.Key(ctx, flow.ID(id)) }),
		command("rotate ID", "Replace a secret and print it once", func(ctx context.Context, a *flow.App, id string) (any, error) { return a.Rotate(ctx, flow.ID(id)) }),
		command("revoke ID", "Revoke an issuer or session", func(ctx context.Context, a *flow.App, id string) (any, error) { return id, a.Revoke(ctx, flow.ID(id)) }))
	return group
}

func identities() *cobra.Command {
	group := &cobra.Command{Use: "identities", Short: "Manage profiles, role assignments and sessions"}
	var in flow.Login
	var sets, roles []string
	var empty, clear bool
	login := command("login EXTERNAL", "Issue a session for an authenticated external subject", func(ctx context.Context, a *flow.App, external string) (any, error) {
		fields, err := parseFields(sets)
		if err != nil {
			return nil, err
		}
		in.External = external
		in.Profile = fields
		if empty {
			in.Scope = []string{}
		}
		return a.Login(ctx, in)
	})
	flags := login.Flags()
	flags.StringArrayVar(&sets, "set", nil, "profile field=value, null clears a field")
	flags.StringSliceVar(&in.Assign, "assign", nil, "add persistent assignments")
	flags.StringSliceVar(&in.Scope, "scope", nil, "request only these assigned roles")
	flags.BoolVar(&empty, "empty", false, "request no roles")
	flags.DurationVar(&in.TTL, "ttl", 0, "session lifetime (default service limit)")
	login.MarkFlagsMutuallyExclusive("scope", "empty")
	grant := command("grant ID", "Replace all assigned roles", func(ctx context.Context, a *flow.App, id string) (any, error) {
		if len(roles) == 0 && !clear {
			return nil, errors.New("specify --roles or --clear")
		}
		return id, a.Grant(ctx, flow.ID(id), roles)
	})
	grant.Flags().StringSliceVar(&roles, "roles", nil, "new role list")
	grant.Flags().BoolVar(&clear, "clear", false, "remove all roles")
	grant.MarkFlagsMutuallyExclusive("roles", "clear")
	group.AddCommand(login, grant, command("get ID", "Read a profile and role assignments", func(ctx context.Context, a *flow.App, id string) (any, error) { return a.Identity(ctx, flow.ID(id)) }))
	return group
}
