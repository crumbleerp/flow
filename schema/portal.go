package schema

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

type Portals struct {
	Open map[string]Portal
	Wait string
	When PortalWhen
}
type PortalWhen struct{ Completed Effects }
type Portal struct {
	Stage  string
	Repeat string
	Watch  []string
}

func (d Definition) portals() error {
	visiting, done := map[string]bool{}, map[string]bool{}
	var visit func(string) error
	visit = func(key string) error {
		if done[key] {
			return nil
		}
		visiting[key] = true
		b := d.Boards[key]
		for i, st := range b.Stages {
			path := fmt.Sprintf("boards.%s.stages[%d]", key, i)
			if st.Outcome != "" && (!name.MatchString(st.Outcome) || len(st.To) > 0 || st.Portals != nil || st.Entry != (Entry{})) {
				return invalid(path+".outcome", "expected a named terminal outcome without entry permissions or portals")
			}
			group := st.Portals
			if group == nil {
				continue
			}
			path += ".portals"
			if len(group.Open) == 0 {
				return invalid(path+".open", "expected portal targets")
			}
			if !slices.Contains([]string{"", "all", "any", "none"}, group.Wait) {
				return invalid(path+".wait", "expected all, any or none")
			}
			if err := group.When.Completed.validate(path+".when.completed", d.Schemas[b.Schema], false); err != nil {
				return err
			}
			for _, target := range slices.Sorted(maps.Keys(group.Open)) {
				p := path + ".open." + target
				rule := group.Open[target]
				next, ok := d.Boards[target]
				if !ok || next.Schema != b.Schema {
					return invalid(p, "unknown board or incompatible record schema")
				}
				if visiting[target] {
					return invalid(p, "portal cycle")
				}
				if err := visit(target); err != nil {
					return err
				}
				if err := rule.validate(p, next, d.Schemas[b.Schema]); err != nil {
					return err
				}
			}
		}
		visiting[key] = false
		done[key] = true
		return nil
	}
	for _, key := range slices.Sorted(maps.Keys(d.Boards)) {
		if err := visit(key); err != nil {
			return err
		}
	}
	return nil
}

func (r Portal) validate(path string, b Board, s Schema) error {
	if !slices.Contains([]string{"", "new", "reuse"}, r.Repeat) {
		return invalid(path+".repeat", "expected new or reuse")
	}
	if (r.Repeat == "reuse") != (len(r.Watch) > 0) {
		return invalid(path+".watch", "specify watched fields only and always with reuse")
	}
	seen := map[string]bool{}
	for _, field := range r.Watch {
		key := strings.TrimPrefix(field, "record.")
		if _, ok := s.Fields[key]; !ok || seen[key] {
			return invalid(path+".watch", "unknown or repeated watched field")
		}
		seen[key] = true
	}
	stages := map[string]Stage{}
	for _, st := range b.Stages {
		stages[st.ID] = st
	}
	if !stages[r.Stage].Entry.Portal {
		return invalid(path+".stage", "target must allow portal entry")
	}
	if !reachable(stages, r.Stage) {
		return invalid(path+".stage", "no reachable outcome")
	}
	return nil
}

// CanFinish checks both sides of transitions starting at an existing placement.
func (b Board) CanFinish(id string) bool {
	stages := map[string]Stage{}
	for _, s := range b.Stages {
		stages[s.ID] = s
	}
	return reachable(stages, id)
}

func reachable(stages map[string]Stage, id string) bool {
	pending := []string{id}
	reached := map[string]bool{id: true}
	for len(pending) > 0 {
		st := stages[pending[0]]
		pending = pending[1:]
		if st.Outcome != "" {
			return true
		}
		for _, to := range st.To {
			from := stages[to].From
			if !reached[to] && (from == nil || slices.Contains(from, st.ID)) {
				reached[to] = true
				pending = append(pending, to)
			}
		}
	}
	return false
}
