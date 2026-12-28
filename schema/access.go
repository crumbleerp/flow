package schema

import (
	"maps"
	"slices"
	"time"

	"github.com/crumbleerp/flow/expression"
)

type Role struct {
	Chat    []string
	Extends []string
	Boards  map[string]Grant
	Records map[string]Columns
}
type Grant struct {
	Allow []string
	Where string
}
type Columns struct {
	View []string
	Edit []string
}
type Service struct {
	Roles   []string
	Default string
	TTL     string
}

func (d Definition) access() error {
	seen := map[string]bool{}
	var visit func(string) error
	visit = func(id string) error {
		path := "roles." + id
		if !name.MatchString(id) || id == "admin" {
			return invalid(path, "invalid or reserved role")
		}
		if done, ok := seen[id]; ok {
			if !done {
				return invalid(path+".extends", "inheritance cycle")
			}
			return nil
		}
		seen[id] = false
		role := d.Roles[id]
		for i, v := range role.Chat {
			if (v != "instance" && v != "service") || slices.Contains(role.Chat[:i], v) {
				return invalid(path+".chat", "expected distinct instance or service scopes")
			}
		}
		for i, k := range role.Extends {
			if _, ok := d.Roles[k]; !ok || slices.Contains(role.Extends[:i], k) {
				return invalid(path+".extends", "unknown or duplicate role")
			}
			if err := visit(k); err != nil {
				return err
			}
		}
		for _, board := range slices.Sorted(maps.Keys(role.Boards)) {
			g := role.Boards[board]
			p := path + ".boards." + board
			b, ok := d.Boards[board]
			if !ok {
				return invalid(p, "unknown board")
			}
			if len(g.Allow) == 0 {
				return invalid(p+".allow", "missing actions")
			}
			for i, v := range g.Allow {
				if !slices.Contains([]string{"view", "edit", "create", "move", "attach", "link", "discuss", "files", "events", "*"}, v) || slices.Contains(g.Allow[:i], v) || v == "*" && len(g.Allow) > 1 {
					return invalid(p+".allow", "invalid or repeated action")
				}
			}
			if g.Where != "" {
				if _, err := expression.CompileFor(g.Where, d.Schemas[b.Schema].Types(), "actor"); err != nil {
					return invalid(p+".where", err.Error())
				}
			}
		}
		for _, key := range slices.Sorted(maps.Keys(role.Records)) {
			c := role.Records[key]
			p := path + ".records." + key
			spec, ok := d.Schemas[key]
			if !ok {
				return invalid(p, "unknown schema")
			}
			for _, action := range []string{"view", "edit"} {
				fields := c.View
				if action == "edit" {
					fields = c.Edit
				}
				for i, v := range fields {
					if v == "*" && len(fields) == 1 {
						continue
					}
					f, ok := spec.Fields[v]
					if !ok || slices.Contains(fields[:i], v) || action == "edit" && f.Managed {
						return invalid(p+"."+action, "unknown, repeated or managed field")
					}
				}
			}
		}
		seen[id] = true
		return nil
	}
	for _, id := range slices.Sorted(maps.Keys(d.Roles)) {
		if err := visit(id); err != nil {
			return err
		}
	}
	for _, id := range slices.Sorted(maps.Keys(d.Services)) {
		s := d.Services[id]
		p := "services." + id
		if !name.MatchString(id) || s.Roles == nil {
			return invalid(p, "expected a valid service with roles")
		}
		for i, v := range s.Roles {
			if _, ok := d.Roles[v]; !ok || slices.Contains(s.Roles[:i], v) {
				return invalid(p+".roles", "unknown or repeated role")
			}
		}
		if s.Default != "" && !slices.Contains(s.Roles, s.Default) {
			return invalid(p+".default", "expected an allowed role")
		}
		if s.TTL != "" {
			if duration, err := time.ParseDuration(s.TTL); err != nil || duration < time.Second {
				return invalid(p+".ttl", "expected a duration of at least one second")
			}
		}
	}
	return nil
}
