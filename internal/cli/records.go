package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"strings"

	"github.com/crumbleerp/flow"
	"github.com/spf13/cobra"
)

func records() *cobra.Command {
	group := &cobra.Command{Use: "records", Short: "Manage records in the applied configuration"}
	var parent, linked, kind string
	var createStage, board, before, after string
	var sets []string
	var list flow.List
	var move flow.Move
	create := command("create BOARD", "Create a record and its first placement", func(ctx context.Context, a *flow.App, arg string) (any, error) {
		fields, err := parseFields(sets)
		if err != nil {
			return nil, err
		}
		return a.Records(arg).Create(ctx, flow.Create{Parent: flow.ID(parent), Stage: createStage, Fields: fields})
	})
	create.Flags().StringArrayVar(&sets, "set", nil, "field=value (plain text or JSON literal), repeatable")
	create.Flags().StringVar(&parent, "parent", "", "parent record UUID for an atomic subtask")
	create.PreRunE = func(cmd *cobra.Command, _ []string) error {
		if cmd.Flags().Changed("parent") && parent == "" {
			return errors.New("expected parent UUID")
		}
		return nil
	}
	create.Flags().StringVar(&createStage, "stage", "", "creation stage (defaults to initial)")
	get := command("get ID", "Read a record and its active placements", func(ctx context.Context, a *flow.App, arg string) (any, error) {
		return a.Get(ctx, flow.ID(arg))
	})
	read := command("list BOARD", "List active records in board order", func(ctx context.Context, a *flow.App, arg string) (any, error) {
		if linked != "" || kind != "" {
			if linked == "" || kind == "" {
				return nil, errors.New("provide --linked and --kind together")
			}
			list.Linked = &flow.Linked{Record: flow.ID(linked), Kind: kind}
		}
		return a.Records(arg).List(ctx, list)
	})
	read.Flags().StringVar(&linked, "linked", "", "anchor record UUID")
	read.Flags().StringVar(&kind, "kind", "", "direction from the anchor, e.g. children")
	read.MarkFlagsRequiredTogether("linked", "kind")
	read.Flags().StringArrayVar(&list.Where, "where", nil, "record predicate, repeat for AND")
	read.Flags().StringArrayVar(&list.Order, "order", nil, "sort field, prefix with - for descending, repeatable")
	read.Flags().StringVar(&list.Stage, "stage", "", "filter by stage")
	read.PreRunE = func(cmd *cobra.Command, _ []string) error {
		return validatePage(cmd, list.Limit, "linked", "kind", "stage")
	}
	read.Flags().IntVar(&list.Limit, "limit", 100, "maximum records (1-1000)")
	shift := command("move ID", "Move or reorder a placement", func(ctx context.Context, a *flow.App, arg string) (any, error) {
		if board == "" || move.Version < 1 {
			return nil, errors.New("provide --board and a positive --version")
		}
		move.Position.Before = flow.ID(before)
		move.Position.After = flow.ID(after)
		return a.Records(board).Move(ctx, flow.ID(arg), move)
	})
	shift.Flags().StringVar(&board, "board", "", "board key (required)")
	shift.Flags().Int64Var(&move.Version, "version", 0, "expected record version (required)")
	shift.Flags().StringVar(&move.Stage, "to", "", "destination stage")
	shift.Flags().StringVar(&before, "before", "", "destination placement ID to precede")
	shift.Flags().StringVar(&after, "after", "", "destination placement ID to follow")
	shift.Flags().StringVar(&move.Position.Edge, "edge", "", "first or last")
	shift.MarkFlagsMutuallyExclusive("before", "after", "edge")
	var patch []string
	var version int64
	edit := command("edit ID", "Patch supplied fields", func(ctx context.Context, a *flow.App, arg string) (any, error) {
		if version < 1 {
			return nil, errors.New("provide a positive --version")
		}
		fields, err := parseFields(patch)
		if err != nil {
			return nil, err
		}
		return a.Edit(ctx, flow.ID(arg), flow.Edit{Version: version, Fields: fields})
	})
	edit.Flags().Int64Var(&version, "version", 0, "expected record version (required)")
	edit.Flags().StringArrayVar(&patch, "set", nil, "field=value, null clears an optional field")
	var target, entry string
	var expectedVersion int64
	attach := command("attach ID", "Place an existing record on another board", func(ctx context.Context, a *flow.App, arg string) (any, error) {
		if target == "" || entry == "" || expectedVersion < 1 {
			return nil, errors.New("provide --board, --stage and a positive --version")
		}
		return a.Records(target).Attach(ctx, flow.ID(arg), flow.Attach{Version: expectedVersion, Stage: entry})
	})
	attach.Flags().StringVar(&target, "board", "", "destination board")
	attach.Flags().StringVar(&entry, "stage", "", "permitted attachment stage")
	attach.Flags().Int64Var(&expectedVersion, "version", 0, "expected record version")
	group.AddCommand(create, get, read, shift, edit, attach)
	for _, op := range []struct {
		name, help string
		call       func(*flow.App, context.Context, flow.ID, int64) (flow.State, error)
	}{
		{"archive", "Hide a record and freeze its placements", (*flow.App).Archive},
		{"restore", "Restore an archived record", (*flow.App).Restore},
		{"delete", "Permanently soft-delete a record without recovery", (*flow.App).Delete},
	} {
		var expected int64
		cmd := command(op.name+" ID", op.help, func(ctx context.Context, a *flow.App, arg string) (any, error) {
			if expected < 1 {
				return nil, errors.New("provide a positive --version")
			}
			return op.call(a, ctx, flow.ID(arg), expected)
		})
		cmd.Flags().Int64Var(&expected, "version", 0, "expected record version (required)")
		group.AddCommand(cmd)
	}
	return group
}

type action func(context.Context, *flow.App, string) (any, error)

func command(use, short string, run action) *cobra.Command {
	return operation(use, short, cobra.ExactArgs(1), run)
}

func operation(use, short string, validate cobra.PositionalArgs, run action) *cobra.Command {
	return &cobra.Command{Use: use, Short: short, Args: validate, RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		app, closeApp, err := open(ctx)
		if err != nil {
			return err
		}
		defer closeApp()
		var arg string
		if len(args) > 0 {
			arg = args[0]
		}
		result, err := run(ctx, app, arg)
		if err != nil {
			return err
		}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
	}}
}

func parseFields(sets []string) (flow.Fields, error) {
	fields := flow.Fields{}
	for _, pair := range sets {
		k, v, ok := strings.Cut(pair, "=")
		if !ok || k == "" {
			return nil, errors.New("expected --set field=value")
		}
		if _, dup := fields[k]; dup {
			return nil, fmt.Errorf("duplicate field %s", k)
		}
		var value any = v
		if json.Valid([]byte(v)) {
			d := json.NewDecoder(strings.NewReader(v))
			d.UseNumber()
			if err := d.Decode(&value); err != nil {
				return nil, err
			}
		}
		fields[k] = value
	}
	return fields, nil
}

func validatePage(cmd *cobra.Command, limit int, filters ...string) error {
	if limit < 1 || limit > 1000 {
		return errors.New("expected limit between 1 and 1000")
	}
	for _, flag := range filters {
		if cmd.Flags().Changed(flag) && cmd.Flags().Lookup(flag).Value.String() == "" {
			return fmt.Errorf("expected nonempty --%s", flag)
		}
	}
	return nil
}
