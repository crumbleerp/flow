package graphql

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	g "github.com/ccbrown/api-fu/graphql"
	"github.com/crumbleerp/flow/internal/engine"
)

type handler struct{ host *engine.App }

func New(host *engine.App) http.Handler { return handler{host} }

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func reject(w http.ResponseWriter, status int, msg string) {
	respond(w, status, g.Response{Errors: []*g.Error{{Message: msg}}})
}

func (h handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		reject(w, 405, "use POST")
		return
	}
	auth := strings.Fields(r.Header.Get("Authorization"))
	if len(auth) != 2 || !strings.EqualFold(auth[0], "Bearer") || len(r.Header.Values("Authorization")) != 1 {
		unauthorized(w)
		return
	}
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if media != "application/json" {
		reject(w, 415, "expected application/json")
		return
	}
	var body struct {
		Query         string
		Variables     object
		OperationName string
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&body); err != nil || dec.Decode(new(any)) != io.EOF || len(body.Query) > 65536 {
		reject(w, 400, "expected one JSON operation with a query of at most 64 KiB")
		return
	}
	app := h.host.WithKey(auth[1])
	cat, err := app.Catalog(r.Context())
	var s *g.Schema
	issuer := errors.Is(err, engine.ErrKey)
	if issuer {
		cat.Revision, err = app.IssuerRevision(r.Context())
	}
	if errors.Is(err, engine.ErrKey) {
		unauthorized(w)
		return
	}
	if err != nil {
		reject(w, 503, "Flow unavailable")
		return
	}
	if issuer {
		s, err = issuerSchema(app, cat.Revision)
	} else {
		s, err = build(app, cat)
	}
	if err != nil {
		reject(w, 500, "could not build schema")
		return
	}
	req := &g.Request{Context: r.Context(), Schema: s, Query: body.Query, OperationName: body.OperationName, VariableValues: body.Variables}
	doc, errs := g.ParseAndValidate(req.Query, s, nil, req.ValidateCost(20000, nil, g.FieldCost{Resolver: 1}))
	if len(errs) > 0 {
		respond(w, 400, g.Response{Errors: errs})
		return
	}
	req.Document = doc
	if g.IsSubscription(doc, req.OperationName) {
		stream(w, r, req, app)
		return
	}
	respond(w, 200, g.Execute(req))
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	reject(w, 401, "valid API key required")
}
