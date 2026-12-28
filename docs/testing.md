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
