package schema

import "github.com/crumbleerp/flow/expression"

// Types supplies predicate types for the shared fields of this schema.
func (s Schema) Types() expression.Fields {
	out := expression.Fields{}
	for k, f := range s.Fields {
		typ := f.Type
		switch typ {
		case "email", "enum":
			typ = "string"
		case "array":
			typ = "[]" + f.Items
		}
		out[k] = typ
	}
	return out
}
