<p align="center">
  <img src="docs/assets/header.png" alt="Flow — YAML-driven headless workflow engine, made by Crumble and xlsft" width="100%" />
</p>

<h1 align="center">Flow</h1>

<p align="center">
  A YAML-driven headless workflow engine for Go and PostgreSQL.
</p>

<p align="center">
  <a href="docs/README.md">Documentation</a> ·
  <a href="examples/sales">Example</a> ·
  <a href="CONTRIBUTING.md">Contributing</a> ·
  <a href="LICENSE">Apache-2.0</a>
</p>

## Try Flow

Flow compiles YAML and applies [transactional PostgreSQL migrations](docs/migrations.md), including field renames, backfills and stage transfers.
[Embedded Go](docs/records.md) supports record lifecycle, movement and manual order. [Portals](docs/portals.md) support nested and parallel reviews. [Relations](docs/relations.md) connect independent tasks and dependencies. [Identity and permissions](docs/access.md) apply to records and [event subscriptions](docs/events.md) in Go and the CLI. [GraphQL](docs/graphql.md) generates a permission-aware schema from the active configuration. [Discussions](docs/discussion.md) support threaded comments and reactions. [Attachments](docs/attachments.md) use optional S3 storage for direct card files and private message media. The [TypeScript SDK and Nuxt module](docs/clients.md) use session introspection and support build-time types in Nuxt.

With Go 1.26.3 or later, validate the included sales workflow offline.

~~~sh
go run ./cmd/flow validate -c examples/sales/flow.yaml
~~~

The [board](examples/sales/flow.yaml) references a [lead schema](examples/sales/schemas/lead.yaml).
Its processing stage declares two destinations and a shared status change.

~~~yaml
- id: processing
  from: [queue]
  to: [accepted, rejected]
  when:
    enter:
      set: {status: processing}
~~~

To preview the database layout, set `FLOW_DATABASE_URL` for a dedicated
PostgreSQL 18 database and run the [CLI](docs/cli.md).

~~~sh
go run ./cmd/flow migrate plan -c examples/sales/flow.yaml
go run ./cmd/flow migrate apply -c examples/sales/flow.yaml
~~~

Read the [YAML reference](docs/configuration.md) and
[migration limits](docs/migrations.md) before applying changes.

## One record, multiple workflows

A contract can be in negotiation on the sales board and under review on the legal
board. Both teams work on the same record. Each team has its own stage, order,
local fields and discussion. A portal can hold the sales process until legal
finishes its review.

Flow is designed for a single tenant per instance, with PostgreSQL for persistence.
The application supplies the interface and handles domain events.

## Benchmarks

Authenticated GraphQL over loopback HTTP, including JSON encoding, server
execution, PostgreSQL and response decoding. Each case starts with 10,000
leads in one queue. Times are milliseconds per request with one client.

| Operation | p50 | p95 | p99 | Requests/s |
| --- | ---: | ---: | ---: | ---: |
| Read one card | 2.01 | 3.22 | 4.10 | 450 |
| First 20 cards in a stage | 2.57 | 3.82 | 4.43 | 360 |
| First 100 cards in board order | 3.92 | 5.52 | 6.73 | 241 |
| Filter by amount and verification, sort by amount, return 50 | 9.92 | 12.65 | 20.86 | 96 |
| Create a card | 3.43 | 4.94 | 5.93 | 271 |
| Edit a card with version checking | 3.71 | 5.78 | 8.77 | 246 |

Eight concurrent readers reached **1,052 requests/s** for the same card.
Each column reports the median of three runs of 200 requests. Apple M4,
macOS arm64, Go 1.26.3, PostgreSQL 18.7 in Docker Desktop. These local
measurements exclude TLS, WAN latency and cold starts.

~~~sh
# Set FLOW_TEST_DATABASE_URL to a disposable PostgreSQL 18 server with CREATEDB.
go test ./internal/e2e -run '^$' -bench '^BenchmarkHTTP$' -cpu=8 -benchtime=200x -count=3
~~~

See [test setup and methodology](docs/testing.md) and the [benchmark queries](internal/e2e/benchmark_test.go).

## Explore the design

- [Events](docs/events.md) covers cursor replay, Go handlers and durable subscriptions.
- [CLI](docs/cli.md#events) shows how to follow a workflow in the terminal.

- [Distribution](docs/releases.md) covers release archives, container images and npm packages.
- [Architecture](docs/design.md) covers shared records, placements and transactions.
- [Workflows](docs/workflow.md) describes stages, transitions, conditions and portals.
- [Access](docs/access.md) explains identities, roles and permissions.
- [Discussion](docs/discussion.md) and [attachments](docs/attachments.md) cover threads and files.
- [Clients](docs/clients.md) outlines the TypeScript SDK and Nuxt module.

[All documentation](docs/README.md) · [Brand assets](docs/brand.md)
