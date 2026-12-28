package graphql

import (
	"errors"

	"github.com/crumbleerp/flow/internal/engine"
)

type failure struct {
	code    string
	message string
}

func (f failure) Error() string      { return f.message }
func (f failure) Extensions() object { return object{"code": f.code} }

func public(err error) error {
	for code, target := range map[string]error{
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
