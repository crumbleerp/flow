package schema

import (
	"maps"
	"slices"
)

// Prepare applies creation defaults, user input and entry effects in that order.
func (s Schema) Prepare(input, effects map[string]any) (map[string]any, error) {
	fields := map[string]any{}
	for k, f := range s.Fields {
		if f.Default != nil {
			fields[k] = f.Default
		}
	}
	for _, k := range slices.Sorted(maps.Keys(input)) {
		f, ok := s.Fields[k]
		if !ok || f.Managed {
			return nil, invalid("fields."+k, "unknown or managed field")
		}
		if !f.accepts(input[k]) {
			return nil, invalid("fields."+k, "invalid "+f.Type)
		}
		fields[k] = input[k]
	}
	for k, v := range effects {
		if !s.Fields[k].accepts(v) {
			return nil, invalid("fields."+k, "invalid entry effect")
		}
		fields[k] = v
	}
	for _, k := range slices.Sorted(maps.Keys(s.Fields)) {
		if s.Fields[k].Required && fields[k] == nil {
			return nil, invalid("fields."+k, "required field")
		}
	}
	return fields, nil
}
