package schema

import (
	"encoding/json"
	"math"
	"net/mail"
	"slices"
	"strings"
	"time"
)

type Field struct {
	Type     string
	Required bool
	Default  any
	Min      *float64
	Values   []string
	Items    string
	Target   string
	Managed  bool
}

func scalar(t string) bool {
	switch t {
	case "string", "boolean", "number", "date", "datetime":
		return true
	}
	return false
}

func (f Field) validate(p string, all map[string]Schema) error {
	if f.Type != "enum" && f.Values != nil {
		return invalid(p+".values", "only enums accept values")
	}
	if f.Type != "array" && f.Items != "" {
		return invalid(p+".items", "only arrays accept items")
	}
	if f.Type != "reference" && f.Target != "" {
		return invalid(p+".target", "only references accept a target")
	}
	if f.Min != nil && (f.Type != "number" || !finite(*f.Min)) {
		return invalid(p+".min", "expected a finite minimum for a number")
	}
	switch f.Type {
	case "enum":
		if len(f.Values) == 0 {
			return invalid(p+".values", "enum requires values")
		}
		for i, v := range f.Values {
			if strings.TrimSpace(v) == "" || slices.Contains(f.Values[:i], v) {
				return invalid(p+".values", "expected unique nonempty strings")
			}
		}
	case "array":
		if !scalar(f.Items) {
			return invalid(p+".items", "expected string, boolean, number, date or datetime")
		}
	case "reference":
		if _, ok := all[f.Target]; !ok {
			return invalid(p+".target", "unknown reference schema")
		}
		if f.Default != nil {
			return invalid(p+".default", "reference defaults are unsupported")
		}
	case "object", "email":
	default:
		if !scalar(f.Type) {
			return invalid(p+".type", "unknown field type")
		}
	}
	if f.Default != nil && !f.accepts(f.Default) {
		return invalid(p+".default", "invalid default for "+f.Type)
	}
	return nil
}
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func (f Field) accepts(value any) bool {
	s, isString := value.(string)
	switch f.Type {
	case "string":
		return isString
	case "email":
		a, err := mail.ParseAddress(s)
		return err == nil && a.Address == s
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "number":
		var n float64
		switch v := value.(type) {
		case json.Number:
			var err error
			n, err = v.Float64()
			if err != nil {
				return false
			}
		case int64:
			n = float64(v)
		case int:
			n = float64(v)
		case uint64:
			n = float64(v)
		case float64:
			n = v
		default:
			return false
		}
		return finite(n) && (f.Min == nil || n >= *f.Min)
	case "date":
		_, err := time.Parse(time.DateOnly, s)
		return err == nil
	case "datetime":
		_, err := time.Parse(time.RFC3339, s)
		return err == nil
	case "enum":
		return isString && slices.Contains(f.Values, s)
	case "reference":
		return isString && len(s) == 36
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "array":
		a, ok := value.([]any)
		for _, item := range a {
			if !(Field{Type: f.Items}).accepts(item) {
				return false
			}
		}
		return ok
	}
	return false
}
