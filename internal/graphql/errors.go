package graphql

import (
	"errors"
	"strings"

	"github.com/crumbleerp/flow/internal/engine"
	"github.com/crumbleerp/flow/internal/storage"
	"github.com/crumbleerp/flow/schema"
)

type failure struct {
	code    string
	message string
}

func (f failure) Error() string      { return f.message }
func (f failure) Extensions() object { return object{"code": f.code} }

func public(err error) error {
	for code, target := range map[string]error{
		"ATTACHMENTS_DISABLED": engine.ErrDisabled, "INVALID_ATTACHMENT": storage.ErrInvalid, "STORAGE_UNAVAILABLE": storage.ErrUnavailable,
		"INVALID_INPUT":   engine.ErrReference,
		"INVALID_COMMENT": engine.ErrComment, "RESOLVED": engine.ErrResolved,
		"RELATION": engine.ErrRelation, "CYCLE": engine.ErrCycle, "CARDINALITY": engine.ErrCardinality,
		"UNAUTHENTICATED": engine.ErrKey, "FORBIDDEN": engine.ErrDenied, "NOT_FOUND": engine.ErrMissing, "CONFLICT": engine.ErrConflict, "INVALID_STAGE": engine.ErrEntry, "INVALID_POSITION": engine.ErrPosition, "INVALID_TRANSITION": engine.ErrTransition, "WAITING": engine.ErrWaiting, "GUARD": engine.ErrGuard, "INVALID_STATE": engine.ErrState,
	} {
		if errors.Is(err, target) {
			return failure{code, target.Error()}
		}
	}
	return failure{"OPERATION_FAILED", "Flow could not complete the operation"}
}

func writeError(err error, columns map[string]schema.Field) error {
	var field *schema.Error
	if errors.As(err, &field) {
		if _, visible := columns[strings.TrimPrefix(field.Path, "fields.")]; visible {
			return failure{"INVALID_INPUT", field.Error()}
		}
	}
	return public(err)
}

var invalidLimit = failure{"INVALID_INPUT", "limit must be between 1 and 1000"}
