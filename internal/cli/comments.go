package cli

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/crumbleerp/flow"
	"github.com/spf13/cobra"
)

func thread(arg string) (flow.Scope, flow.ID, error) {
	kind, id, sep := strings.Cut(arg, ":")
	if arg == "instance" {
		return flow.Scope{Type: arg}, "", nil
	}
	if !sep || id == "" {
		return flow.Scope{}, "", errors.New("expected instance, service:NAME, record:ID, placement:ID or replies:ID")
	}
	if kind == "replies" {
		return flow.Scope{}, flow.ID(id), nil
	}
	return flow.Scope{Type: kind, ID: id}, "", nil
}

func comments() *cobra.Command {
	group := &cobra.Command{Use: "comments", Short: "Discuss instance, service, record and placement topics"}
	var limit int
	var after string
	list := command("list SCOPE", "Page roots or replies:ID in UUID order", func(ctx context.Context, a *flow.App, arg string) (any, error) {
		scope, parent, err := thread(arg)
		if err != nil {
			return nil, err
		}
		if limit < 1 || limit > 1000 {
			return nil, errors.New("expected limit between 1 and 1000")
		}
		return a.Comments(ctx, flow.Comments{Scope: scope, Parent: parent, Limit: limit, After: flow.ID(after)})
	})
	list.Flags().IntVar(&limit, "limit", 100, "comments per page (1-1000)")
	list.Flags().StringVar(&after, "after", "", "exclusive comment UUID")
	group.AddCommand(list)
	for _, op := range []string{"post", "edit", "delete", "pin", "unpin", "resolve", "reopen", "react", "unreact"} {
		var text, parts, symbol string
		var version int
		use := op + " ID"
		if op == "post" {
			use = "post SCOPE"
		}
		cmd := command(use, "Apply "+op+" to a discussion", func(ctx context.Context, a *flow.App, arg string) (any, error) {
			id := flow.ID(arg)
			switch op {
			case "pin", "unpin":
				return a.Pin(ctx, id, op == "pin")
			case "resolve", "reopen":
				return a.Resolve(ctx, id, op == "resolve")
			case "react", "unreact":
				return a.React(ctx, id, symbol, op == "react")
			case "delete":
				return a.DeleteComment(ctx, id, version)
			}
			content := []flow.Part{{Type: "text", Text: text}}
			if parts != "" {
				if !json.Valid([]byte(parts)) {
					return nil, flow.ErrComment
				}
				dec := json.NewDecoder(strings.NewReader(parts))
				dec.DisallowUnknownFields()
				content = nil
				if err := dec.Decode(&content); err != nil {
					return nil, err
				}
			}
			if op == "edit" {
				return a.EditComment(ctx, id, version, content)
			}
			scope, parent, err := thread(arg)
			if err != nil {
				return nil, err
			}
			return a.Post(ctx, flow.Post{Scope: scope, Parent: parent, Content: content})
		})
		if op == "edit" || op == "delete" {
			cmd.Flags().IntVar(&version, "version", 0, "expected comment version")
			_ = cmd.MarkFlagRequired("version")
		}
		if op == "post" || op == "edit" {
			cmd.Flags().StringVar(&text, "text", "", "single text part")
			cmd.Flags().StringVar(&parts, "content", "", "ordered JSON parts")
			cmd.MarkFlagsOneRequired("text", "content")
			cmd.MarkFlagsMutuallyExclusive("text", "content")
		}
		if op == "react" || op == "unreact" {
			cmd.Flags().StringVar(&symbol, "symbol", "", "reaction symbol")
			_ = cmd.MarkFlagRequired("symbol")
		}
		group.AddCommand(cmd)
	}
	return group
}
