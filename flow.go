// Package flow provides embedded access to a migrated Flow database.
package flow

import (
	"context"
	"net/http"

	"github.com/crumbleerp/flow/event"
	"github.com/crumbleerp/flow/internal/engine"
	"github.com/crumbleerp/flow/internal/graphql"
	"github.com/crumbleerp/flow/internal/storage"
)

// Open connects a trusted host to the applied configuration.
// Call Close on the returned application when the host shuts down.
func Open(ctx context.Context, url string) (*App, error) {
	return engine.Open(ctx, url)
}

// OpenWithStorage configures runtime credentials. The migrated YAML selects the bucket.
func OpenWithStorage(ctx context.Context, url string, auth Credentials) (*App, error) {
	return engine.OpenWithStorage(ctx, url, auth)
}

type (
	Credentials = storage.Credentials
	File        = engine.File
	Upload      = engine.Upload
	Ticket      = engine.Ticket

	Scope        = engine.Scope
	Comment      = engine.Comment
	Part         = engine.Part
	Post         = engine.Post
	Comments     = engine.Comments
	Reaction     = engine.Reaction
	Issuer       = engine.Issuer
	Key          = engine.Key
	Login        = engine.Login
	Identity     = engine.Identity
	Credential   = engine.Credential
	Subscription = engine.Subscription
	Subscribe    = event.Options
	Handler      = event.Handler
	Event        = event.Event
	Filter       = event.Filter
	Cursor       = event.Cursor
	Review       = engine.Review
	Branch       = engine.Branch
	App          = engine.App
	Records      = engine.Records
	Query        = engine.Query

	ID        = engine.ID
	Fields    = engine.Fields
	Record    = engine.Record
	Relation  = engine.Relation
	Links     = engine.Links
	Placement = engine.Placement
	Position  = engine.Position
	State     = engine.State

	Create = engine.Create
	Attach = engine.Attach
	List   = engine.List
	Linked = engine.Linked
	Move   = engine.Move
	Edit   = engine.Edit
)

var (
	ErrDisabled       = engine.ErrDisabled
	ErrFile           = storage.ErrInvalid
	ErrStorage        = storage.ErrUnavailable
	ErrReference      = engine.ErrReference
	ErrComment        = engine.ErrComment
	ErrResolved       = engine.ErrResolved
	ErrRelation       = engine.ErrRelation
	ErrCardinality    = engine.ErrCardinality
	ErrCycle          = engine.ErrCycle
	ErrDenied         = engine.ErrDenied
	ErrKey            = engine.ErrKey
	ErrConsumerBusy   = engine.ErrConsumerBusy
	ErrConsumerFilter = engine.ErrConsumerFilter
	ErrWaiting        = engine.ErrWaiting
	ErrGuard          = engine.ErrGuard
	ErrMissing        = engine.ErrMissing
	ErrConflict       = engine.ErrConflict
	ErrEntry          = engine.ErrEntry
	ErrBoard          = engine.ErrBoard
	ErrMigration      = engine.ErrMigration
	ErrPosition       = engine.ErrPosition
	ErrTransition     = engine.ErrTransition
	ErrState          = engine.ErrState
)

// GraphQL returns a POST handler. Each request requires its own session bearer key.
func GraphQL(app *App) http.Handler { return graphql.New(app) }
