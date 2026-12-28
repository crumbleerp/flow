<p align="center">
  <img src="docs/assets/header.png" alt="Flow by Crumble and xlsft" width="100%" />
</p>

<h1 align="center">Flow</h1>
<p align="center"><strong>A self-hosted workflow engine for the software you build.</strong></p>
<p align="center">
  <a href="#try-flow">Quickstart</a> ·
  <a href="docs/README.md">Documentation</a> ·
  <a href="docs/graphql.md">GraphQL API</a> ·
  <a href="docs/clients.md">SDK</a> ·
  <a href="https://github.com/crumbleerp/flow/releases/latest">Downloads</a>
</p>

Flow gives your application a backend for sales pipelines, approval queues and task boards. Define fields, stages and permissions in YAML. Flow turns that definition into a GraphQL API and stores your records in PostgreSQL.

Your app owns the interface and signs users in. Flow decides which records they can see, what they can change and where a card can move. Subscribe to events when your app needs to send a notification, sync another system or start a job.

## Try Flow

Start a local sales pipeline with Docker Compose, curl and OpenSSL. Run these commands in an empty directory on macOS or Linux.

~~~sh
curl -fLO https://github.com/crumbleerp/flow/releases/download/v0.1.0/flow-quickstart.tar.gz
tar -xzf flow-quickstart.tar.gz
cd flow
./start
~~~

The [quickstart](https://github.com/crumbleerp/flow/releases/download/v0.1.0/flow-quickstart.tar.gz) includes the Linux binaries for amd64 and arm64, [compose.yaml](compose.yaml) and an editable [flow.yaml](flow.yaml). The launcher creates a local password in `.env`, starts PostgreSQL 18, applies the workflow and serves GraphQL at **http://127.0.0.1:8080/graphql**. Docker fetches the database and certificate images. No Git checkout, registry login or Go toolchain is required.

### Create your first lead

~~~sh
docker compose exec flow /flow records create sales --set name=Alex --set amount=250
~~~

Alex enters `queue` with status `pending`. The sales team can start processing the lead and then accept or reject it. Flow rejects a direct jump from the queue to a decision.

```text
                       ┌── accepted  →  won
queue ── processing ───┤
                       └── rejected  →  lost
```

### Connect your app

Issue a session for the demo manager. Run the next commands in the same shell with jq installed. Keep this token on the server.

~~~sh
export FLOW_TOKEN=$(docker compose exec -T flow /flow identities login demo --assign manager | jq -er .secret)
curl -fsS http://127.0.0.1:8080/graphql \
  -H "Authorization: Bearer $FLOW_TOKEN" -H 'Content-Type: application/json' \
  -d '{"query":"{ list_sales(stage: queue) { id version fields { name status } } }"}'
~~~

The response contains Alex's record ID and current version. The demo manager can edit leads below 1,000. At 1,000 or above, the inherited reader role still reveals the name and status. [How access works →](docs/access.md)

### Move the lead with TypeScript

Install the [TypeScript SDK](https://www.npmjs.com/package/@crumbleerp/flow) in your Node.js application. Save the example as `lead.mts` and run `node lead.mts` with Node.js 24 in the same shell.

~~~sh
npm install @crumbleerp/flow
~~~

~~~ts
import { createClient } from '@crumbleerp/flow'

const flow = createClient({
  endpoint: 'http://127.0.0.1:8080/graphql',
  token: process.env.FLOW_TOKEN!,
})

const [lead] = await flow.records('sales').stage('queue').limit(1).get()
if (lead) {
  const updated = await flow.record(lead.id, lead.version)
    .pipeline('sales').move('processing')

  console.log(updated.stage, updated.fields.status) // processing processing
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
<summary><strong>Manage the local Compose stack</strong></summary>

Edit `flow.yaml` in the extracted directory. Preview changes before applying them.

~~~sh
docker compose run --rm migrate migrate plan -c /flow.yaml
docker compose run --rm migrate migrate apply -c /flow.yaml
docker compose exec flow /flow migrate status
~~~

The server reads the committed definition. Refresh SDK introspection after schema changes. Use `docker compose down` to stop the stack and `./start` to resume. Keep the database volume and its matching `.env` file.

</details>

<details>
<summary><strong>Use Docker with your own PostgreSQL database</strong></summary>

From the extracted directory, export `FLOW_DATABASE_URL` with a database address reachable from the container. Use a free host port. The quickstart binaries let you build the image locally.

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
| `POSTGRES_PASSWORD` | Local database password generated by the launcher. |
| `FLOW_IMAGE` | Image reference used by Compose. The launcher selects the local release build. |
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

Export the S3 credentials before running `./start`. For standalone Docker, pass the variables using `-e` on the server command. Grant the [files permission](examples/sales/files.yaml) to roles that need card attachments. Keep credentials out of YAML. [Storage configuration →](docs/attachments.md)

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
