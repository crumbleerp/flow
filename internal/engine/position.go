package engine

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Position targets a placement in the destination stage, or an absolute edge.
type Position struct {
	Before ID
	After  ID
	Edge   string
}

var ErrPosition = errors.New("invalid placement anchor or edge")

func (s session) rank(ctx context.Context, p Placement, target string, pos Position) (string, bool, error) {
	if pos == (Position{}) {
		if target == p.Stage {
			return p.Position, true, nil
		}
		pos.Edge = "last"
	}
	if pos.Before != "" && pos.After != "" || pos.Edge != "" && (pos.Before != "" || pos.After != "" || pos.Edge != "first" && pos.Edge != "last") {
		return "", false, ErrPosition
	}
	anchor := pos.Before
	if anchor == "" {
		anchor = pos.After
	}
	before := pos.Before != "" || pos.Edge == "last"
	// Exclude the moving placement. An open bound means insertion at an edge.
	const sql = `WITH peers AS NOT MATERIALIZED (
  SELECT id,position,record FROM flow.placements
  WHERE board=$1 AND stage=$2 AND completed IS NULL AND id<>$3
 ), pivot AS (
  SELECT position AS at FROM peers WHERE id=nullif($4,'')::uuid
  AND EXISTS (SELECT FROM flow.records r WHERE r.id=peers.record AND r.archived IS NULL AND r.deleted IS NULL)
  UNION ALL SELECT NULL::numeric WHERE $4=''
 ), bounds AS (
  SELECT CASE WHEN $5 THEN (SELECT max(position) FROM peers WHERE at IS NULL OR position<at) ELSE at END AS lo,
         CASE WHEN $5 THEN at ELSE (SELECT min(position) FROM peers WHERE at IS NULL OR position>at) END AS hi FROM pivot
 )
 SELECT coalesce((lo+hi)*0.5,lo+1,hi-1,1)::text,
        (lo IS NULL OR lo<$6::text::numeric) AND (hi IS NULL OR hi>$6::text::numeric) FROM bounds`
	var rank string
	var unchanged bool
	err := s.QueryRow(ctx, sql, p.Board, target, p.ID, string(anchor), before, p.Position).Scan(&rank, &unchanged)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, ErrPosition
	}
	return rank, unchanged && p.Stage == target, err
}
