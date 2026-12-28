package schema

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

type Effects struct {
	Move      string `json:",omitempty"`
	Set       map[string]any
	Unset     []string       `json:",omitempty"`
	Increment map[string]any `json:",omitempty"`
	Append    map[string]any `json:",omitempty"`
	Remove    map[string]any `json:",omitempty"`
	Emit      []string       `json:",omitempty"`
}

var eventName = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)

func (e Effects) validate(path string, s Schema, hasSource bool) error {
	seen := map[string]bool{}
	check := func(action, key string, value any) error {
		p := path + "." + action + "." + key
		key = strings.TrimPrefix(key, "record.")
		field, ok := s.Fields[key]
		if !ok || seen[key] {
			return invalid(p, "unknown or repeated write target")
		}
		seen[key] = true
		switch action {
		case "set":
			switch value {
			case "$now":
				ok = field.Type == "datetime"
			case "$actor":
				ok = field.Type == "string"
			case "$from.stage":
				ok = hasSource && field.Type == "string"
			default:
				ok = field.accepts(value)
			}
		case "unset":
			ok = !field.Required
		case "increment":
			ok = field.Type == "number" && (Field{Type: "number"}).accepts(value)
		case "append", "remove":
			ok = field.Type == "array" && (Field{Type: field.Items}).accepts(value)
		}
		if !ok {
			return invalid(p, "incompatible action or value")
		}
		return nil
	}
	for _, op := range []struct {
		name   string
		values map[string]any
	}{{"set", e.Set}, {"increment", e.Increment}, {"append", e.Append}, {"remove", e.Remove}} {
		for _, key := range slices.Sorted(maps.Keys(op.values)) {
			if err := check(op.name, key, op.values[key]); err != nil {
				return err
			}
		}
	}
	for _, key := range e.Unset {
		if err := check("unset", key, nil); err != nil {
			return err
		}
	}
	for i, name := range e.Emit {
		if systemEvent(name) {
			return invalid(path+".emit", "reserved system event "+name)
		}
		if !eventName.MatchString(name) || slices.Contains(e.Emit[:i], name) {
			return invalid(path+".emit", "expected distinct dotted event names")
		}
	}
	return nil
}

func systemEvent(name string) bool {
	switch name {
	case "attachment.created", "attachment.deleted", "record.created", "record.updated", "record.deleted", "record.archived", "record.restored",
		"placement.created", "placement.moved", "placement.reordered", "placement.completed",
		"stage.entered", "stage.exited", "field.changed", "portal.completed", "portal.opened", "portal.reused",
		"identity.granted", "key.created", "key.revoked", "key.rotated", "relation.created", "relation.deleted",
		"comment.created", "comment.edited", "comment.deleted", "comment.reacted", "comment.unreacted",
		"thread.pinned", "thread.unpinned", "thread.resolved", "thread.reopened":
		return true
	}
	return false
}
