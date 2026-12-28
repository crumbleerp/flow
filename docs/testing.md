# End-to-end checks

Set FLOW_TEST_DATABASE_URL to a disposable PostgreSQL 18 server with
CREATEDB. From the repository root run `go test -count=1 -v ./internal/e2e`.
Use `go test -race -count=1 ./internal/e2e` to instrument both the tests
and their child binaries. Without this variable the database tests skip.

Each top-level scenario creates a unique database, builds on the same Flow
binary, applies example YAML via the CLI, logs in, binds a loopback port and
uses GraphQL over HTTP. The tests close the server before dropping each
database. They do not inherit application credentials. Run the same package
with `-count=5` to repeat concurrency and restart checks.

The order test uses a deterministic 100-step model with adjacent no-ops and
repeated insertions in the same gap. Other scenarios cover stage effects,
nested reviews and reuse, changes across live migrations, cycle rejection,
thread state, role filtering, key rotation, revocation, SSE replay and
concurrent writes. For the attachment round trip set FLOW_TEST_S3 to an
isolated Moto endpoint with a bucket named flow and set FLOW_S3_ACCESS_KEY
and FLOW_S3_SECRET_KEY to test credentials. The test transfers real bytes
and leaves test objects in the disposable bucket. CI provisions Moto.

## HTTP benchmark

Set FLOW_TEST_DATABASE_URL to a dedicated local PostgreSQL 18 server.
Run the [benchmark suite](../README.md#benchmarks) from the repository root.

~~~sh
go test ./internal/e2e -run '^$' -bench '^BenchmarkHTTP$' -cpu=8 -benchtime=200x -count=3
~~~

A skipped run produces no BenchmarkHTTP rows.
The client runs in the test process. The server runs in a separate
unmodified process built with the current Go toolchain. Each case uses
a fresh database with 10,000 synthetic records, one active queue placement
per lead, amounts 1 through 10,000 and alternating verification flags.
Setup inserts directly and analyzes the tables. No historical events are
seeded. Measured writes use normal transactions, history and outbox.

Single-client cases use five warm-ups and persistent connections. Each
sample includes the full request, decoding and result checks. Percentiles
are nearest ranks. ParallelGet uses Go RunParallel with eight workers at
-cpu=8, one shared client and a single warm-up. Its requests per second
measure aggregate throughput. The cases use an admin session. Role-specific
predicates, additional workflows and network hops can change the results.
The README reports each metric's median across the three runs. Compare
changes on the same machine with the same database and sampling settings.
