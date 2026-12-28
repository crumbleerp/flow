package graphql

import (
	"strconv"
	"time"

	g "github.com/ccbrown/api-fu/graphql"
	"github.com/crumbleerp/flow/internal/engine"
)

func issuerSchema(app *engine.App, revision int64) (*g.Schema, error) {
	session := &g.ObjectType{Name: "Session", Fields: fields{
		"secret":  prop("secret", required(g.StringType), "One-time bearer secret. Keep on the server."),
		"subject": prop("subject", required(g.IDType), "Stable identity within this issuer namespace."),
		"expires": prop("expires", required(g.StringType), "UTC expiration in RFC3339 format."),
	}}
	login := &g.FieldDefinition{Type: required(session), Cost: g.FieldResolverCost(1000), Description: "Issue a scoped session for an authenticated external subject.", Arguments: args{
		"external": input(required(g.StringType), "Stable nonblank identifier up to 512 bytes."),
		"profile":  input(jsonType, "Partial name, avatar and metadata object supplied by variable."),
		"scope":    input(list(g.StringType), "Subset of assigned roles. Omit for all permitted roles, [] for none."),
		"assign":   input(list(g.StringType), "Add persistent roles only if the issuer can assign them."),
		"ttl":      input(g.IntType, "Seconds from 1 to the service cap. Defaults to the cap, at most 86400."),
	}, Resolve: func(c g.FieldContext) (any, error) {
		profile, _ := c.Arguments["profile"].(object)
		in := engine.Login{External: c.Arguments["external"].(string), Profile: profile, Scope: roles(c.Arguments["scope"]), Assign: roles(c.Arguments["assign"])}
		if ttl, ok := c.Arguments["ttl"].(int); ok {
			if ttl < 1 || ttl > 86400 {
				return nil, failure{"INVALID_INPUT", "invalid session lifetime"}
			}
			in.TTL = time.Duration(ttl) * time.Second
		}
		cred, err := app.Login(c.Context, in)
		if err != nil {
			return nil, public(err)
		}
		return object{"subject": string(cred.Key.Subject), "secret": cred.Secret, "expires": cred.Key.Expires.UTC().Format(time.RFC3339Nano)}, nil
	}}
	return g.NewSchema(&g.SchemaDefinition{
		Query:      &g.ObjectType{Name: "Query", Fields: fields{"revision": {Type: required(g.IDType), Description: "Applied configuration revision.", Resolve: func(g.FieldContext) (any, error) { return strconv.FormatInt(revision, 10), nil }}}},
		Mutation:   &g.ObjectType{Name: "Mutation", Fields: fields{"login": login}},
		Directives: map[string]*g.DirectiveDefinition{"skip": g.SkipDirective, "include": g.IncludeDirective},
	})
}

func roles(raw any) []string {
	if raw == nil {
		return nil
	}
	values := raw.([]any)
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = v.(string)
	}
	return out
}
