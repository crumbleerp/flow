package cli

import (
	"context"
	"errors"

	"github.com/crumbleerp/flow"
	"github.com/spf13/cobra"
)

func relations() *cobra.Command {
	group := &cobra.Command{Use: "relations", Short: "Manage links between records"}
	var target, kind, after string
	var in flow.Links
	list := command("list RECORD", "List visible incident links in UUID order", func(ctx context.Context, a *flow.App, id string) (any, error) {
		in.After = flow.ID(after)
		return a.Relations(ctx, flow.ID(id), in)
	})
	list.Flags().StringVar(&in.Kind, "kind", "", "direction name, defaults to all incident links")
	list.Flags().StringVar(&after, "after", "", "exclusive relation UUID")
	list.PreRunE = func(cmd *cobra.Command, _ []string) error { return validatePage(cmd, in.Limit, "kind", "after") }
	list.Flags().IntVar(&in.Limit, "limit", 100, "visible links per page (1-1000)")
	link := command("link RECORD", "Create a directed or symmetric link", func(ctx context.Context, a *flow.App, id string) (any, error) {
		if target == "" || kind == "" {
			return nil, errors.New("provide --target and --kind")
		}
		return a.Link(ctx, flow.ID(id), kind, flow.ID(target))
	})
	link.Flags().StringVar(&target, "target", "", "destination record UUID")
	link.Flags().StringVar(&kind, "kind", "", "canonical or inverse name")
	unlink := command("unlink ID", "Remove a relation by UUID, preserving both records", func(ctx context.Context, a *flow.App, id string) (any, error) {
		return a.Unlink(ctx, flow.ID(id))
	})
	group.AddCommand(link, unlink, list)
	return group
}
