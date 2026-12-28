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

### Docker Compose

From a fresh checkout, start the [sales workflow](examples/sales/access.yaml)
with Docker Compose v2 or later. The [Compose file](compose.yaml) starts
PostgreSQL 18, applies the YAML once the database is ready, then starts
GraphQL on `127.0.0.1:8080`. No Go installation or S3 bucket is required.

~~~sh
git clone https://github.com/crumbleerp/flow.git
cd flow
(umask 077 && printf 'POSTGRES_PASSWORD=%s\n' "$(openssl rand -hex 24)" > .env)
docker compose up -d --wait
docker compose exec flow /flow records create sales --set name=Alex
~~~

Keep the generated password for subsequent starts. If GHCR requires a login,
use the [public release image](#load-the-release-image) and rerun Compose.

Issue a read-only session and query the card with curl and jq.

~~~sh
token=$(docker compose exec -T flow /flow identities login demo --assign reader | jq -er .secret)
curl -fsS http://127.0.0.1:8080/graphql \
  -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
  -d '{"query":"{ list_sales { stage fields { name status } } }"}'
~~~

Expect Alex in `queue` with status `pending`. Run `docker compose down` to
stop the services and keep the database volume. Run `docker compose up -d --wait`
to start again. Review [migration limits](docs/migrations.md) before changing
the YAML.

### Docker with an existing database

Use a dedicated PostgreSQL 18 database reachable from inside the container.
Export `FLOW_DATABASE_URL` in your shell first. Run from the repository root
with port 8080 free.

~~~sh
image=${FLOW_IMAGE:-ghcr.io/crumbleerp/flow:v0.1.0}
docker run --rm -e FLOW_DATABASE_URL -v "$PWD/examples:/examples:ro" "$image" \
  migrate apply -c /examples/sales/access.yaml
docker run -d --name flow --read-only -p 127.0.0.1:8080:8080 \
  -e FLOW_DATABASE_URL "$image"
docker exec flow /flow migrate status
~~~

#### Load the release image

With Docker's containerd image store, load the same multi-platform image
from [GitHub Releases](https://github.com/crumbleerp/flow/releases/tag/v0.1.0).
Run from the checkout, then retry the startup commands in the same shell.

~~~sh
base=https://github.com/crumbleerp/flow/releases/download/v0.1.0
curl -fsSL "$base/flow.oci.tar" -o flow.oci.tar
curl -fsSL "$base/SHA256SUMS" | grep ' flow.oci.tar$' | shasum -a 256 -c -
id=$(docker load -i flow.oci.tar | sed -n 's/^Loaded image ID: //p')
docker tag "$id" flow:local
export FLOW_IMAGE=flow:local
~~~

### Configuration

| Variable | Where to set it | Purpose |
| --- | --- | --- |
| `POSTGRES_PASSWORD` | Compose `.env` | Required for the bundled database. Use a URL-safe password. |
| `FLOW_IMAGE` | Compose or shell | Optional image override. Defaults to `ghcr.io/crumbleerp/flow:v0.1.0`. |
| `FLOW_DATABASE_URL` | Flow | Required PostgreSQL URI. Compose builds it from the database password. |
| `FLOW_S3_ACCESS_KEY`, `FLOW_S3_SECRET_KEY` | Flow | Set both for S3 attachments. Leave both unset otherwise. |
| `FLOW_S3_SESSION_TOKEN` | Flow | Optional token for temporary S3 credentials. |
| `FLOW_API_KEY` | Scoped CLI calls only | Leave unset for server startup and migrations. HTTP clients send a Bearer token. |

For [attachments](docs/attachments.md), change the migration command to use
[files.yaml](examples/sales/files.yaml). Set `storage.s3.bucket`, `region`,
optional `prefix` and an endpoint reachable by both Flow and clients.
Compose passes through exported S3 credentials. For standalone Docker add
`-e FLOW_S3_ACCESS_KEY -e FLOW_S3_SECRET_KEY` and, if needed,
`-e FLOW_S3_SESSION_TOKEN` to the server command. Keep credentials out of YAML.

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

- [Embedded Go](docs/records.md), [GraphQL](docs/graphql.md) and [TypeScript and Nuxt](docs/clients.md) cover application integration.
- [Portals](docs/portals.md) and [relations](docs/relations.md) explain parallel workflows and subtasks.

- [Events](docs/events.md) covers cursor replay, Go handlers and durable subscriptions.
- [CLI](docs/cli.md#events) shows how to follow a workflow in the terminal.

- [Distribution](docs/releases.md) covers release archives, container images and npm packages.
- [Architecture](docs/design.md) covers shared records, placements and transactions.
- [Workflows](docs/workflow.md) describes stages, transitions, conditions and portals.
- [Access](docs/access.md) explains identities, roles and permissions.
- [Discussion](docs/discussion.md) and [attachments](docs/attachments.md) cover threads and files.
- [Clients](docs/clients.md) outlines the TypeScript SDK and Nuxt module.

[All documentation](docs/README.md) · [Brand assets](docs/brand.md)
