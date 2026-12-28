package schema

import (
	"fmt"

	"slices"

	"github.com/crumbleerp/flow/expression"
)

type Board struct {
	Schema string
	Stages []Stage
}
type Stage struct {
	Portals *Portals `json:",omitempty"`
	Outcome string   `json:",omitempty"`
	Guard   string   `json:",omitempty"`
	ID      string
	Name    string
	Initial bool
	Entry   Entry
	From    []string
	To      []string
	When    When
}
type Entry struct{ Create, Attach, Portal bool }
type When struct {
	Enter Effects
	Exit  *Effects `json:",omitempty"`
}

func (b Board) validate(p string, all map[string]Schema) error {
	s, ok := all[b.Schema]
	if !ok {
		return invalid(p+".schema", "unknown record schema")
	}
	if len(b.Stages) == 0 {
		return invalid(p+".stages", "at least one stage is required")
	}
	ids := map[string]bool{}
	initial := false
	for i, stage := range b.Stages {
		path := fmt.Sprintf("%s.stages[%d]", p, i)
		if !name.MatchString(stage.ID) || ids[stage.ID] {
			return invalid(path+".id", "invalid or duplicate stage")
		}
		ids[stage.ID] = true
		if stage.Initial {
			if initial || !stage.Entry.Create {
				return invalid(path+".initial", "expected one default with entry.create enabled")
			}
			initial = true
		}
		if stage.Guard != "" {
			if _, err := expression.Compile(stage.Guard, s.Types()); err != nil {
				return invalid(path+".guard", err.Error())
			}
		}
		if stage.When.Exit != nil && stage.When.Exit.Move != "" {
			return invalid(path+".when.exit.move", "move is not allowed during exit")
		}
		if err := stage.When.Enter.validate(path+".when.enter", s, !stage.Entry.Create && !stage.Entry.Attach && !stage.Entry.Portal); err != nil {
			return err
		}
		if stage.When.Exit != nil {
			if err := stage.When.Exit.validate(path+".when.exit", s, true); err != nil {
				return err
			}
		}
	}
	for i, stage := range b.Stages {
		path := fmt.Sprintf("%s.stages[%d]", p, i)
		for _, rule := range []struct {
			key  string
			list []string
		}{{"from", stage.From}, {"to", stage.To}} {
			for j, id := range rule.list {
				if !ids[id] || id == stage.ID || slices.Contains(rule.list[:j], id) {
					return invalid(path+"."+rule.key, "unknown, repeated or self transition "+id)
				}
			}
		}
	}
	return b.automatic(p)
}
