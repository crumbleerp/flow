package schema

import (
	"maps"
	"slices"

	"github.com/crumbleerp/flow/expression"
)

// Prepare applies creation defaults, user input and entry effects in that order.
func (s Schema) Prepare(input, effects map[string]any) (map[string]any, error) {
	fields := s.defaults(input)
	if err := s.Check(input, false); err != nil {
		return nil, err
	}
	for k, v := range effects {
		if v == nil && !s.Fields[k].Required {
			delete(fields, k)
			continue
		}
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

// Check validates a direct write. Only patches may clear optional fields.
func (s Schema) Check(input map[string]any, clear bool) error {
	for _, k := range slices.Sorted(maps.Keys(input)) {
		f, ok := s.Fields[k]
		if !ok || f.Managed {
			return invalid("fields."+k, "unknown or managed field")
		}
		if clear && input[k] == nil && !f.Required {
			continue
		}
		if !f.accepts(input[k]) {
			return invalid("fields."+k, "invalid "+f.Type)
		}

	}
	return nil
}

func (s Schema) defaults(input map[string]any) map[string]any {
	fields := map[string]any{}
	for k, f := range s.Fields {
		if f.Default != nil {
			fields[k] = f.Default
		}
	}
	maps.Copy(fields, input)
	return fields
}

// Allows checks the candidate record before entry assignments run.
func (s Schema) Allows(stage Stage, fields map[string]any, creating bool) (bool, error) {
	if stage.Guard == "" {
		return true, nil
	}
	p, err := expression.Compile(stage.Guard, s.Types())
	if err != nil {
		return false, err
	}
	if creating {
		fields = s.defaults(fields)
	}
	return p.Match(fields)
}
