<p align="center">
  <img src="docs/assets/header.png" alt="Flow by Crumble and xlsft" width="100%" />
</p>

<h1 align="center">Flow</h1>
<p align="center"><strong>Define a workflow in YAML. Get a GraphQL API backed by PostgreSQL.</strong></p>
<p align="center">
  <a href="#install-flow">Install</a> ·
  <a href="#docker-compose">Docker Compose</a> ·
  <a href="docs/README.md">Documentation</a> ·
  <a href="docs/graphql.md">GraphQL API</a> ·
  <a href="docs/clients.md">SDK</a> ·
  <a href="https://github.com/crumbleerp/flow/releases/latest">Downloads</a>
</p>

## Install Flow

Run this on a Linux server with Docker Engine, Compose v2 or later, Buildx, curl, tar and OpenSSL. The release supports amd64 and arm64.

~~~sh
curl -fsSL https://github.com/crumbleerp/flow/releases/latest/download/install.sh | sudo sh
~~~

The [installer](scripts/install.sh) installs and starts Flow and PostgreSQL 18 in `/opt/flow`. It generates a database password, applies [flow.yaml](flow.yaml) and checks that GraphQL requires authentication. You start with an empty sales board. No users or keys are created.

**Endpoint** · `http://127.0.0.1:8080/graphql`. For remote clients, put an HTTPS reverse proxy in front of this address. PostgreSQL stays on the private Compose network.

## Docker Compose

Prefer to manage the stack yourself? Run this block as root on a fresh host with the same prerequisites. The [server archive](https://github.com/crumbleerp/flow/releases/latest/download/flow-server.tar.gz) includes the Compose file, editable workflow and prebuilt binaries. No registry login or source checkout is required.

~~~sh
(
  set -eu
  mkdir -m 700 /opt/flow
  cd /opt/flow
  base=https://github.com/crumbleerp/flow/releases/latest/download
  curl -fsSLO "$base/flow-server.tar.gz"
  curl -fsSLO "$base/flow-server.tar.gz.sha256"
  sha256sum -c flow-server.tar.gz.sha256
  tar -xzf flow-server.tar.gz --strip-components=1
  chmod 644 flow.yaml
  password=$(openssl rand -hex 32)
  (umask 077 && printf 'POSTGRES_PASSWORD=%s\n' "$password" > .env)
  docker compose up -d --build --wait
)
~~~

<details>
<summary><strong>View compose.yaml</strong></summary>

~~~yaml
x-flow: &flow
  build: ./image
  read_only: true
  environment:
    FLOW_DATABASE_URL: postgres://flow:${POSTGRES_PASSWORD:?Set POSTGRES_PASSWORD}@db:5432/flow?sslmode=disable
    FLOW_S3_ACCESS_KEY:
    FLOW_S3_SECRET_KEY:
    FLOW_S3_SESSION_TOKEN:

services:
  db:
    image: postgres:18-alpine
    restart: unless-stopped
    environment:
      POSTGRES_USER: flow
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:?Set POSTGRES_PASSWORD}
    volumes:
      - data:/var/lib/postgresql
    healthcheck:
      test: ["CMD", "pg_isready", "-U", "flow", "-h", "127.0.0.1"]
      interval: 2s
      timeout: 3s
      retries: 30

  migrate:
    <<: *flow
    depends_on:
      db: {condition: service_healthy}
    volumes:
      - ./flow.yaml:/flow.yaml:ro
    command: ["migrate", "apply", "-c", "/flow.yaml"]

  flow:
    <<: *flow
    restart: unless-stopped
    depends_on:
      migrate: {condition: service_completed_successfully}
    ports:
      - "127.0.0.1:8080:8080"

volumes:
  data:
~~~

</details>

### Manage the server

Run these commands as root in `/opt/flow`. Both services restart with Docker unless explicitly stopped. Enable Docker on boot and back up the PostgreSQL volume, `.env` and `flow.yaml`. [Operations and upgrades →](docs/releases.md#self-hosted-server)

~~~sh
cd /opt/flow
docker compose ps
docker compose exec flow /flow migrate status
~~~

### Connect your app

On the server, issue a session for an application identity. Replace `sales-api` with your own identifier. The [manager role](flow.yaml) can read and change sales records. Keep the token on your backend. This example uses jq.

~~~sh
export FLOW_TOKEN=$(docker compose exec -T flow /flow identities login sales-api --assign manager | jq -er .secret)
curl -fsS http://127.0.0.1:8080/graphql \
  -H "Authorization: Bearer $FLOW_TOKEN" -H 'Content-Type: application/json' \
  -d '{"query":"{ list_sales(stage: queue) { id version fields { name status } } }"}'
~~~

A new instance returns `{"data":{"list_sales":[]}}`. [Configure roles and session lifetimes →](docs/access.md)

### Move a lead with TypeScript

Install the [TypeScript SDK](https://www.npmjs.com/package/@crumbleerp/flow) in your application. Set `FLOW_TOKEN` and `FLOW_ENDPOINT` in the server environment. Pass the ID of the lead you want to process as `leadId`.

~~~sh
npm install @crumbleerp/flow
~~~

~~~ts
import { createClient } from '@crumbleerp/flow'

const flow = createClient({
  endpoint: process.env.FLOW_ENDPOINT!,
  token: process.env.FLOW_TOKEN!,
})

export function processLead(leadId: string, version: number) {
  return flow.record(leadId, version).pipeline('sales').move('processing')
}
~~~

The SDK discovers the schema for the current session. If someone else edits the lead first, the write returns `CONFLICT`. Read the latest version before deciding whether to retry.

### Use Flow in Nuxt 4

The [Nuxt module](https://www.npmjs.com/package/@crumbleerp/flow-nuxt) includes the TypeScript client. In a server route, call `useFlow(event)` to use the incoming Bearer token.

~~~sh
npm install @crumbleerp/flow-nuxt
~~~

~~~ts
// nuxt.config.ts
export default defineNuxtConfig({
  modules: ['@crumbleerp/flow-nuxt'],
  flow: { endpoint: 'http://127.0.0.1:8080/graphql' },
})
~~~

[Connect your session and generate types →](docs/clients.md#nuxt-4)

## Define the rules once

The change above updates two things. The card moves to a new stage on the sales board, and the record's shared status changes. This excerpt from [flow.yaml](flow.yaml) defines both behaviors.

~~~yaml
- id: processing
  from: [queue]
  to: [accepted, rejected]
  when:
    enter:
      set: {status: processing}
~~~

Every client follows the same rules. A move commits its field changes, history and events together. If a guard fails, the card stays in its original stage.

| When you need to… | Use |
| --- | --- |
| Ask legal and finance to review the same contract in parallel | [Portals](docs/portals.md) give each board its own stage and let the parent wait for one or all reviews. |
| Split a request into independent tasks | [Relations](docs/relations.md) connect separate records as subtasks or dependencies. |
| Notify a customer after approval | [Events](docs/events.md) let your worker subscribe to a domain event and resume from a saved cursor. |
| Keep a discussion private to one review team | [Threads](docs/discussion.md) scope replies and media to a placement. [Attachments](docs/attachments.md) can also belong to the shared record. |
| Rename a field or merge stages on a live board | [Migrations](docs/migrations.md) check the proposed mapping and move existing data in a transaction. |

## Run Flow

One instance serves one tenant. Run the [standalone server](docs/cli.md) alongside your application or [embed Flow in Go](docs/records.md). Both use a dedicated PostgreSQL 18 database.

<details>
<summary><strong>Change the workflow</strong></summary>

Edit `flow.yaml` in `/opt/flow`. Preview changes before applying them.

~~~sh
docker compose run --rm migrate migrate plan -c /flow.yaml
docker compose run --rm migrate migrate apply -c /flow.yaml
docker compose exec flow /flow migrate status
~~~

The server reads the committed definition. Refresh SDK introspection after schema changes. Use `docker compose down` to stop the stack and `docker compose up -d --wait` to resume. Keep the database volume and its matching `.env` file.

</details>

<details>
<summary><strong>Use Docker with your own PostgreSQL database</strong></summary>

From `/opt/flow`, export `FLOW_DATABASE_URL` with a database address reachable from the container. Use a free host port. The bundled binaries let you build the image locally.

~~~sh
docker buildx build --load -t flow:local image
docker run --rm -e FLOW_DATABASE_URL -v "$PWD/flow.yaml:/flow.yaml:ro" \
  flow:local migrate apply -c /flow.yaml
docker run -d --name flow --read-only -p 127.0.0.1:8080:8080 \
  -e FLOW_DATABASE_URL flow:local
~~~

If you have [registry access](https://github.com/orgs/crumbleerp/packages/container/flow), you can use `ghcr.io/crumbleerp/flow:v0.1.0` in place of `flow:local` and skip the build. [All release formats →](docs/releases.md)

</details>

<details>
<summary><strong>Environment variables and S3 storage</strong></summary>

| Variable | Purpose |
| --- | --- |
| `FLOW_DATABASE_URL` | Required PostgreSQL connection URI. Compose constructs it automatically. |
| `POSTGRES_PASSWORD` | Database password generated during installation. |
| `FLOW_S3_ACCESS_KEY`, `FLOW_S3_SECRET_KEY` | Set both to enable authenticated object storage. |
| `FLOW_S3_SESSION_TOKEN` | Include when using temporary storage credentials. |
| `FLOW_API_KEY` | Restricts CLI calls to a session. Leave unset for startup and migrations. |

For file uploads, add the following top-level block to `flow.yaml` and point it at an existing bucket. Use an endpoint reachable by both the server and clients.

~~~yaml
storage:
  s3:
    endpoint: https://s3.example.org
    region: us-east-1
    bucket: team-files
    prefix: flow/
~~~

Export the S3 credentials in `.env` before running `docker compose up -d --wait`. For standalone Docker, pass the variables using `-e` on the server command. Grant the [files permission](examples/sales/files.yaml) to roles that need card attachments. Keep credentials out of YAML. [Storage configuration →](docs/attachments.md)

</details>

## Benchmarks

The following requests ran against a local Flow server with **10,000 leads**. Latency includes authentication, GraphQL execution, PostgreSQL and JSON encoding and decoding.

| GraphQL operation | p50 (ms) | p95 (ms) | p99 (ms) | Requests/s |
| --- | ---: | ---: | ---: | ---: |
| Read one lead | 2.01 | 3.22 | 4.10 | 450 |
| List 20 leads in one stage | 2.57 | 3.82 | 4.43 | 360 |
| List 100 leads in board order | 3.92 | 5.52 | 6.73 | 241 |
| Filter and sort 50 matching leads | 9.92 | 12.65 | 20.86 | 96 |
| Create a lead | 3.43 | 4.94 | 5.93 | 271 |
| Edit a lead with a version check | 3.71 | 5.78 | 8.77 | 246 |

One client per row, median of three runs of 200 requests each. Eight concurrent readers of the same card reached **1,052 requests/s**. Measured over loopback HTTP on Apple M4, macOS arm64, Go 1.26.3 and PostgreSQL 18.7 in Docker Desktop. Network distance, TLS and cold starts are excluded.

[Reproduce the benchmark](docs/testing.md#http-benchmark) · [Inspect the queries](internal/e2e/benchmark_test.go)

## Resources

[Documentation](docs/README.md) · [Workflow examples](examples/workflow) · [Releases](https://github.com/crumbleerp/flow/releases) · [Contributing](CONTRIBUTING.md) · [Apache 2.0](LICENSE)
