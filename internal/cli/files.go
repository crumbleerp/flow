package cli

import (
	"context"
	"errors"

	"github.com/crumbleerp/flow"
	"github.com/spf13/cobra"
)

func files() *cobra.Command {
	group := &cobra.Command{Use: "files", Short: "Manage S3 attachments and signed upload or download URLs"}
	var in flow.Upload
	upload := command("upload SCOPE", "Reserve a PUT for card:ID or a discussion scope", func(ctx context.Context, a *flow.App, arg string) (any, error) {
		scope, parent, err := thread(arg)
		if err != nil || parent != "" {
			return nil, errors.New("expected card:ID, record:ID, placement:ID, service:NAME or instance")
		}
		in.Scope = scope
		return a.Upload(ctx, in)
	})
	upload.Flags().StringVar(&in.Name, "name", "", "display filename")
	upload.Flags().StringVar(&in.Type, "type", "", "MIME type without parameters")
	upload.Flags().IntVar(&in.Size, "size", 0, "exact size in bytes (1–104857600)")
	for _, key := range []string{"name", "type", "size"} {
		_ = upload.MarkFlagRequired(key)
	}
	var after string
	var limit, batch int
	list := command("list RECORD", "List direct card files", func(ctx context.Context, a *flow.App, id string) (any, error) {
		return a.Files(ctx, flow.ID(id), flow.ID(after), limit)
	})
	list.Flags().StringVar(&after, "after", "", "exclusive attachment UUID")
	list.Flags().IntVar(&limit, "limit", 100, "maximum files (1-1000)")
	list.PreRunE = func(cmd *cobra.Command, _ []string) error { return validatePage(cmd, limit, "after") }
	cleanup := operation("cleanup", "Remove stale staging and unclaimed objects as trusted host", cobra.NoArgs, func(ctx context.Context, a *flow.App, _ string) (any, error) { return a.Cleanup(ctx, batch) })
	cleanup.Flags().IntVar(&batch, "limit", 100, "maximum rows (1-1000)")
	cleanup.PreRunE = func(cmd *cobra.Command, _ []string) error { return validatePage(cmd, batch) }
	group.AddCommand(upload, list, cleanup,
		command("confirm ID", "Verify a completed upload", func(ctx context.Context, a *flow.App, id string) (any, error) { return a.Confirm(ctx, flow.ID(id)) }),
		command("get ID", "Read attachment metadata", func(ctx context.Context, a *flow.App, id string) (any, error) { return a.File(ctx, flow.ID(id)) }),
		command("download ID", "Sign a private GET", func(ctx context.Context, a *flow.App, id string) (any, error) { return a.Download(ctx, flow.ID(id)) }),
		command("delete ID", "Detach a direct card file", func(ctx context.Context, a *flow.App, id string) (any, error) {
			return id, a.DeleteFile(ctx, flow.ID(id))
		}))
	return group
}
