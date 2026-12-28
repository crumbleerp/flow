package e2e

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Seed only the read model. Measured writes use the HTTP server, including its
// history and outbox. Every sub-benchmark gets the same starting population.
func populated(b *testing.B) (*instance, object) {
	b.Helper()
	s := start(b, sales)
	ctx := b.Context()
	c, err := pgx.Connect(ctx, s.dsn)
	if err != nil {
		b.Fatal(err)
	}
	defer c.Close(ctx)
	_, err = c.Exec(ctx, `WITH records AS (
 INSERT INTO flow.records(schema) SELECT 'lead' FROM generate_series(1,10000) RETURNING id
 ), numbered AS (SELECT id,row_number() OVER (ORDER BY id) n FROM records),
 leads AS (INSERT INTO data.lead(id,name,amount,verified,status)
 SELECT id,'Lead '||n,n,n%2=0,'pending' FROM numbered)
 INSERT INTO flow.placements(record,board,stage,position) SELECT id,'sales','queue',n FROM numbered;
 ANALYZE flow.placements; ANALYZE flow.records; ANALYZE data.lead`)
	if err != nil {
		b.Fatal(err)
	}
	var id string
	if err := c.QueryRow(ctx, "SELECT id::text FROM data.lead WHERE amount=5000").Scan(&id); err != nil {
		b.Fatal(err)
	}
	return s, object{"id": id, "version": 1}
}

func measure(b *testing.B, fn func()) {
	b.Helper()
	var samples []time.Duration
	for b.Loop() {
		start := time.Now()
		fn()
		samples = append(samples, time.Since(start))
	}
	slices.Sort(samples)
	for _, pct := range []int{50, 95, 99} {
		d := samples[(len(samples)*pct+99)/100-1]
		b.ReportMetric(float64(d.Microseconds())/1000, fmt.Sprintf("p%d-ms", pct))
	}
	b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "req/s")
}

func BenchmarkHTTP(b *testing.B) {
	for _, tc := range []struct {
		name, q string
		count   int
	}{
		{"Get", get, 0},
		{"Queue20", `{rows:list_sales(stage:queue,limit:20){id stage version fields{name amount status}}}`, 20},
		{"Filter50", `{rows:list_sales(where:{amount:{gte:5000},verified:{eq:true}},orderBy:[amount_desc],limit:50){id fields{name amount}}}`, 50},
		{"Board100", `{rows:list_sales(limit:100){id stage position version fields{name amount status}}}`, 100},
		{"Create", create, 0},
		{"Edit", edit, 0},
	} {
		b.Run(tc.name, func(b *testing.B) {
			s, vars := populated(b)
			n := 0
			run := func() {
				n++
				if tc.q == create || tc.q == edit {
					vars["fields"] = object{"name": "Measured", "amount": n}
				}
				result := s.query(b, s.admin, tc.q, vars)
				if tc.count > 0 {
					if len(result["rows"].([]any)) != tc.count {
						b.Fatal("incorrect result length")
					}
				} else {
					card := result["card"].(object)
					if card["id"] == nil {
						b.Fatal("missing card")
					}
					if tc.q == edit {
						vars["version"] = card["version"]
					}
				}
			}
			for range 5 {
				run()
			}
			measure(b, run)
		})
	}
	b.Run("ParallelGet", func(b *testing.B) {
		s, vars := populated(b)
		s.query(b, s.admin, get, vars)
		b.ResetTimer()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				r, err := s.call(b.Context(), s.admin, get, vars)
				if err != nil || len(r.Errors) > 0 || r.Data["card"] == nil {
					b.Error(err, r.Errors)
					return
				}
			}
		})
		b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "req/s")
	})
}
