package schema

import (
	"maps"
	"slices"
)

// Relation describes one stored direction. Inverse is a traversal name.
type Relation struct {
	Inverse     string
	Cardinality string
	Symmetric   bool
	Acyclic     bool
}

func defaults() map[string]Relation {
	return map[string]Relation{
		"parent":  {Inverse: "children", Cardinality: "one", Acyclic: true},
		"blocks":  {Inverse: "blocked_by", Cardinality: "many", Acyclic: true},
		"related": {Symmetric: true, Cardinality: "many"},
	}
}

func (d Definition) Links() map[string]Relation {
	defs := defaults()
	for k, v := range d.Relations {
		if v.Cardinality == "" {
			v.Cardinality = "many"
		}
		defs[k] = v
	}
	return defs
}

func (d Definition) relations() error {
	builtin := defaults()
	defs := d.Links()
	used := map[string]bool{}
	for _, key := range slices.Sorted(maps.Keys(defs)) {
		v := defs[key]
		path := "relations." + key
		if !name.MatchString(key) {
			return invalid(path, "invalid relation name")
		}
		if b, ok := builtin[key]; ok && b != v {
			return invalid(path, "cannot redefine a built-in relation")
		}
		if v.Cardinality != "many" && v.Cardinality != "one" {
			return invalid(path+".cardinality", "expected one or many")
		}
		if v.Inverse != "" {
			_, exists := defs[v.Inverse]
			if v.Symmetric || !name.MatchString(v.Inverse) || exists || used[v.Inverse] {
				return invalid(path+".inverse", "invalid or conflicting inverse")
			}
			used[v.Inverse] = true
		}
	}
	return nil
}
