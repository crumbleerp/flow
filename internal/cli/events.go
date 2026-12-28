package cli

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/crumbleerp/flow"
	"github.com/spf13/cobra"
)

func events() *cobra.Command {
	group := &cobra.Command{Use: "events", Short: "Replay and follow committed workflow events"}
	var name, board, stage, record, placement, visit, consumer, field string
	var after int64
	var limit int
	flags := group.PersistentFlags()
	flags.StringVar(&name, "name", "*", "event name, prefix.* or *")
	flags.StringVar(&field, "field", "", "shared field key for field.changed")
	flags.StringVar(&board, "board", "", "board key")
	flags.StringVar(&stage, "stage", "", "stage key")
	flags.StringVar(&record, "record", "", "record UUID")
	flags.StringVar(&placement, "placement", "", "placement UUID")
	flags.StringVar(&visit, "visit", "", "portal visit UUID")
	flags.Int64Var(&after, "after", 0, "exclusive cursor (list: beginning, watch: current tail)")
	filter := func() flow.Filter {
		return flow.Filter{Name: name, Field: field, Board: board, Stage: stage, Record: flow.ID(record), Placement: flow.ID(placement), Visit: flow.ID(visit)}
	}
	list := &cobra.Command{Use: "list", Short: "Print one page of events as JSON", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		if limit < 1 || limit > 1000 {
			return errors.New("limit must be between 1 and 1000")
		}
		app, closeApp, err := open(cmd.Context())
		if err != nil {
			return err
		}
		defer closeApp()
		page, err := app.Events(cmd.Context(), filter(), flow.Cursor(after), limit)
		if err != nil {
			return err
		}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(page)
	}}
	list.Flags().IntVar(&limit, "limit", 100, "page size (1-1000)")
	watch := &cobra.Command{Use: "watch", Short: "Stream newline-delimited JSON until interrupted", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		app, closeApp, err := open(cmd.Context())
		if err != nil {
			return err
		}
		defer closeApp()
		opts := flow.Subscribe{Filter: filter(), Consumer: consumer, Attempts: 1}
		if cmd.Flags().Changed("after") {
			cursor := flow.Cursor(after)
			opts.After = &cursor
		}
		enc := json.NewEncoder(cmd.OutOrStdout())
		sub, err := app.Subscribe(cmd.Context(), opts, func(_ context.Context, e flow.Event) error { return enc.Encode(e) })
		if err != nil {
			return err
		}
		return sub.Wait()
	}}
	watch.Flags().StringVar(&consumer, "consumer", "", "durable consumer name (acknowledges after stdout write)")
	group.AddCommand(list, watch)
	return group
}
