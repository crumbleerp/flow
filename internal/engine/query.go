package engine

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/crumbleerp/flow/expression"
	"github.com/crumbleerp/flow/schema"
	"github.com/jackc/pgx/v5"
)

// Query is an immutable board read. Each builder method returns a new query.
type Query struct {
	records Records
	input   List
}

func (r Records) Query() Query { return Query{records: r} }
func (q Query) Where(predicate string) Query {
	q.input.Where = append(slices.Clone(q.input.Where), predicate)
	return q
}

// Linked follows one relation from record before filtering, sorting and limiting the board.
func (q Query) Linked(record ID, kind string) Query {
	q.input.Linked = &Linked{Record: record, Kind: kind}
	return q
}
func (q Query) Stage(id string) Query { q.input.Stage = id; return q }
func (q Query) OrderBy(key string) Query {
	q.input.Order = append(slices.Clone(q.input.Order), key)
	return q
}
func (q Query) Limit(size int) Query                      { q.input.Limit = size; return q }
func (q Query) Get(ctx context.Context) ([]Record, error) { return q.records.List(ctx, q.input) }

func (in List) byStage() bool { return in.Stage == "" && len(in.Order) == 0 }

func (in List) compile(s schema.Schema, access policy, board string, args []any) (string, []any, error) {
	types := s.Types()
	var sql strings.Builder
	var keys []string
	if len(in.Where) > 32 || len(in.Order) > 16 {
		return "", nil, errors.New("maximum 32 filters and 16 sort keys")
	}
	for _, source := range in.Where {
		p, err := expression.Compile(source, types)
		if err != nil {
			return "", nil, err
		}
		keys = append(keys, p.Keys()...)
		filter, bound, err := p.SQL("d", len(args))
		if err != nil {
			return "", nil, err
		}
		sql.WriteString(" AND ")
		sql.WriteString(filter)
		args = append(args, bound...)
	}
	for _, sort := range in.Order {
		keys = append(keys, strings.TrimPrefix(sort, "-"))
	}
	restriction, args, err := access.restrict(board, slices.Compact(keys), args)
	if err != nil {
		return "", nil, err
	}
	sql.WriteString(restriction)
	if in.byStage() {
		sql.WriteString(" AND p.stage=stages.key ORDER BY p.position LIMIT $3")
		return sql.String(), args, nil
	}
	sql.WriteString(" ORDER BY ")
	seen := map[string]bool{}
	for _, sort := range in.Order {
		key, desc := strings.CutPrefix(sort, "-")
		typ := types[key]
		if typ == "" || typ == "object" || strings.HasPrefix(typ, "[]") || seen[key] {
			return "", nil, errors.New("expected unique scalar sort fields")
		}
		seen[key] = true
		sql.WriteString(pgx.Identifier{"d", key}.Sanitize())
		if typ == "string" {
			sql.WriteString(` COLLATE "C"`)
		}
		if desc {
			sql.WriteString(" DESC")
		}
		sql.WriteString(" NULLS LAST, ")
	}
	if in.Stage == "" {
		sql.WriteString("array_position($2::text[],p.stage),")
	}
	sql.WriteString("p.position,p.id LIMIT $3")
	return sql.String(), args, nil
}
