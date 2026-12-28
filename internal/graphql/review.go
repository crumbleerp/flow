package graphql

import (
	"maps"
	"slices"

	g "github.com/ccbrown/api-fu/graphql"
	"github.com/crumbleerp/flow/internal/engine"
)

var branchType = &g.ObjectType{Name: "Branch", Fields: fields{
	"board":     prop("board", g.StringType, "Target board key."),
	"placement": prop("placement", g.IDType, "Child placement UUID."),
	"outcome":   prop("outcome", g.StringType, "Named outcome, absent while pending."),
	"reused":    prop("reused", g.BooleanType, "Whether this result came from an earlier visit."),
}}
var reviewType = &g.ObjectType{Name: "Review", Fields: fields{
	"id":        prop("id", g.IDType, "Portal visit UUID."),
	"wait":      prop("wait", g.StringType, "Configured wait policy."),
	"waiting":   prop("waiting", g.BooleanType, "Whether parent movement is blocked."),
	"completed": prop("completed", g.BooleanType, "Whether this group reached its completion condition."),
	"branches":  prop("branches", list(branchType), "Branches visible to the acting identity."),
}}

func review(r *engine.Review) any {
	if r == nil {
		return nil
	}
	branches := make([]object, 0, len(r.Branches))
	for _, board := range slices.Sorted(maps.Keys(r.Branches)) {
		b := r.Branches[board]
		item := object{"board": board, "placement": string(b.Placement), "reused": b.Reused}
		if b.Outcome != "" {
			item["outcome"] = b.Outcome
		}
		branches = append(branches, item)
	}
	return object{"id": string(r.ID), "wait": r.Wait, "waiting": r.Waiting, "completed": r.Completed, "branches": branches}
}
