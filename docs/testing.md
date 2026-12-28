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
