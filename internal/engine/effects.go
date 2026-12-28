package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/crumbleerp/flow/schema"
)

// Compute one patch so exit and entry never expose an intermediate row.
func (s session) effects(ctx context.Context, r Record, from string, creating bool, blocks ...*schema.Effects) (Fields, error) {
	fields := s.def.Schemas[r.Schema].Fields
	current := maps.Clone(r.Fields)
	if current == nil {
		current = Fields{}
	}
	if creating {
		for k, f := range fields {
			if _, ok := current[k]; !ok && f.Default != nil {
				current[k] = f.Default
			}
		}
	}
	patch := Fields{}
	for _, e := range blocks {
		if e == nil {
			continue
		}
		for path, value := range e.Set {
			switch value {
			case "$actor":
				value = s.actor
			case "$now":
				value = s.now.UTC().Format(time.RFC3339Nano)
			case "$from.stage":
				value = from
			}
			patch[strings.TrimPrefix(path, "record.")] = value
		}
		for _, path := range e.Unset {
			patch[strings.TrimPrefix(path, "record.")] = nil
		}
		for path, delta := range e.Increment {
			key := strings.TrimPrefix(path, "record.")
			if current[key] == nil {
				return nil, fmt.Errorf("increment requires an existing value for %s", key)
			}
			var sum string
			if err := s.QueryRow(ctx, "SELECT ($1::text::numeric+$2::text::numeric)::text", fmt.Sprint(current[key]), fmt.Sprint(delta)).Scan(&sum); err != nil {
				return nil, err
			}
			patch[key] = json.Number(sum)
		}
		for path, item := range e.Append {
			key := strings.TrimPrefix(path, "record.")
			a, ok := current[key].([]any)
			if !ok {
				return nil, fmt.Errorf("append requires an existing array for %s", key)
			}
			patch[key] = append(slices.Clone(a), item)
		}
		for path, item := range e.Remove {
			key := strings.TrimPrefix(path, "record.")
			a, ok := current[key].([]any)
			if !ok {
				return nil, fmt.Errorf("remove requires an existing array for %s", key)
			}
			patch[key] = slices.DeleteFunc(slices.Clone(a), func(v any) bool {
				if fields[key].Items == "datetime" {
					x, err := time.Parse(time.RFC3339Nano, fmt.Sprint(v))
					y, other := time.Parse(time.RFC3339Nano, fmt.Sprint(item))
					return err == nil && other == nil && x.Round(time.Microsecond).Equal(y.Round(time.Microsecond))
				}
				if fields[key].Items != "number" {
					return v == item
				}
				x, ok := new(big.Rat).SetString(fmt.Sprint(v))
				y, valid := new(big.Rat).SetString(fmt.Sprint(item))
				return ok && valid && x.Cmp(y) == 0
			})
		}
		maps.Copy(current, patch)
	}
	return patch, nil
}
