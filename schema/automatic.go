package schema

import (
	"fmt"
	"slices"
)

func (b Board) automatic(path string) error {
	stages := map[string]Stage{}
	for _, st := range b.Stages {
		stages[st.ID] = st
	}
	edges := map[string]string{}
	for i, st := range b.Stages {
		key := fmt.Sprintf("%s.stages[%d].", path, i)
		target := st.When.Enter.Move
		if st.Portals != nil {
			if target != "" {
				return invalid(key+"when.enter.move", "use portals.when.completed.move on a portal stage")
			}
			target = st.Portals.When.Completed.Move
			key += "portals.when.completed.move"
		} else {
			key += "when.enter.move"
		}
		if target == "" {
			continue
		}
		from := stages[target].From
		if !slices.Contains(st.To, target) || from != nil && !slices.Contains(from, st.ID) {
			return invalid(key, "automatic move must be permitted at both ends")
		}
		edges[st.ID] = target
		for next := target; next != ""; next = edges[next] {
			if next == st.ID {
				return invalid(key, "automatic movement cycle")
			}
		}
	}
	return nil
}
