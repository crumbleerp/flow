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
	Attachment ID             `json:"attachment,omitempty"`
	Comment    ID             `json:"comment,omitempty"`
	Relation   ID             `json:"relation,omitempty"`
	ID         ID             `json:"id"`
	Cursor     Cursor         `json:"cursor"`
	Name       string         `json:"name"`
	Operation  ID             `json:"operation"`
	Ordinal    int            `json:"ordinal"`
	Record     ID             `json:"record"`
	Version    int64          `json:"version"`
	Actor      string         `json:"actor"`
	Created    time.Time      `json:"created"`
	Board      string         `json:"board,omitempty"`
	Stage      string         `json:"stage,omitempty"`
	Placement  ID             `json:"placement,omitempty"`
	Visit      ID             `json:"visit,omitempty"`
	Payload    map[string]any `json:"payload"`
}

type Filter struct {
	Field     string `json:"field,omitempty"`
	Name      string `json:"name"`
	Record    ID     `json:"record,omitempty"`
	Board     string `json:"board,omitempty"`
	Stage     string `json:"stage,omitempty"`
	Placement ID     `json:"placement,omitempty"`
	Visit     ID     `json:"visit,omitempty"`
}

var pattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*(\.\*)?$`)

var uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
var key = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

func (f Filter) Validate() error {
	for _, id := range []ID{f.Record, f.Visit, f.Placement} {
		if id != "" && !uuid.MatchString(string(id)) {
			return errors.New("expected a UUID in event filter")
		}
	}
	for _, k := range []string{f.Board, f.Stage, f.Field} {
		if k != "" && !key.MatchString(k) {
			return errors.New("expected a board, stage or field key in event filter")
		}
	}

	if f.Name != "*" && (!pattern.MatchString(f.Name) || !strings.Contains(f.Name, ".")) {
		return errors.New("expected a dotted event name, prefix.* or *")
	}
	return nil
}
