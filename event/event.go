// Package event defines Flow's immutable event envelope and routing filters.
package event

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

type ID string
type Cursor int64

type Event struct {
	ID        ID             `json:"id"`
	Cursor    Cursor         `json:"cursor"`
	Name      string         `json:"name"`
	Operation ID             `json:"operation"`
	Ordinal   int            `json:"ordinal"`
	Record    ID             `json:"record"`
	Version   int64          `json:"version"`
	Actor     string         `json:"actor"`
	Created   time.Time      `json:"created"`
	Board     string         `json:"board,omitempty"`
	Stage     string         `json:"stage,omitempty"`
	Placement ID             `json:"placement,omitempty"`
	Visit     ID             `json:"visit,omitempty"`
	Payload   map[string]any `json:"payload"`
}

type Filter struct {
	Name      string `json:"name"`
	Record    ID     `json:"record,omitempty"`
	Board     string `json:"board,omitempty"`
	Stage     string `json:"stage,omitempty"`
	Placement ID     `json:"placement,omitempty"`
	Visit     ID     `json:"visit,omitempty"`
}

var pattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*(\.\*)?$`)

func (f Filter) Validate() error {
	if f.Name != "*" && (!pattern.MatchString(f.Name) || !strings.Contains(f.Name, ".")) {
		return errors.New("expected a dotted event name, prefix.* or *")
	}
	return nil
}
