# Flow

`crumbleerp/flow` is a single-tenant headless workflow engine. Go, PostgreSQL,
YAML, GraphQL, CLI, embedded Go and a TypeScript client with a Nuxt module.
The layout and commands below are
targets for implementation. Keep this file accurate as packages land.

## Working agreement

- Keep commits atomic. One independently reviewable and reversible change per commit.
- Keep the engine small. No dashboard, AI, built-in business integrations or general scripting runtime.
- Use English for public errors, CLI help, comments and documentation. Explain only
  non-obvious invariants, decisions and failure modes in comments.
- Read docs/design.md before changing a public contract. Distinguish agreed
  behavior from proposals. Update examples, docs and tests with contract changes.
- Use the approved Flow mark (01, ≈) from assets/. Preserve the proportions
  documented in docs/brand.md. Get approval before changing the mark.

## Package boundaries

- Keep only `flow.go` in the root for the embedded API. Put implementation and contract tests in `internal/engine`. `cmd/flow` wires dependencies and
  runs the server and CLI. Keep business decisions out of entry points.
- Keep reusable config, schema, query, expression, workflow, event and
  identity packages public as needed. Keep postgres, migration, graphql, server
  and cli adapters internal. Use pgx, Cobra, net/http and log/slog.
  Keep names short and avoid catch-all utils, helpers and common packages.
- One engine owns authorization, validation, actions and state changes across
  GraphQL, CLI and embedded calls. Adapters only translate inputs and outputs.
- `sdk/typescript` owns the framework-independent client. `sdk/nuxt` depends on it.
  Runtime introspection lives in TypeScript. Only Nuxt generates declarations.
  Keep Nuxt imports out of the client. No generated per-project SDKs, Go client
  or Python client. The embedded Go package remains part of the engine.
- Keep examples under examples/ and design decisions under docs/.

## Documentation is part of each change

- Update the relevant reference page and examples in the same atomic change as
  the behavior. Link new pages from docs/README.md. Mark draft, implemented and
  deprecated features explicitly. Do not claim an example ran unless it did.
- For every public field document its full path, type, required status, default,
  allowed values, scope, interactions, validation errors and a realistic example.
  Explain omitted vs empty values. Cover permissions and migration impact.
- Document GraphQL types and arguments in the schema for introspection, CLI
  commands in help, and SDK methods in exported types. Include a successful
  example and a failure or boundary case. Check terminology across all surfaces.
- Test examples against the actual parser or adapter as it lands. Check links,
  YAML and example outputs. Keep documentation in English and examples free of
  credentials. Record unresolved decisions as proposals, never implicit defaults.
- Document changes to role inheritance, row filters, portal behavior, attachment
  availability, event payloads and deletion semantics before merging them.

## Go

- Format with gofmt. Prefer small concrete types and explicit constructors.
  Keep interfaces narrow and define them at the consumer. Use typed IDs, inputs
  and errors at boundaries. Limit untyped data to schema-driven values.
- Put context.Context first for request-scoped work. Pass dependencies explicitly.
  Propagate cancellation into database and stream operations. Release resources
  and stop goroutines on shutdown. No mutable package-level application state.
- Return errors with operation context and preserve causes. Never panic on user
  input. Expose stable error codes and field paths without leaking SQL or secrets.
- Use idiomatic zero values. Distinguish absent, explicitly cleared, false and
  zero for updates. Never infer field deletion from an empty string or zero.
- Load runtime settings centrally at startup. Pass validated settings into the
  engine. Do not read environment variables in domain code. Keep development
  defaults isolated and credentials out of source, examples, logs and responses.

## Data and contracts

- Prefer short, nested fields in YAML, GraphQL and SDKs. Group lifecycle effects
  under `when.enter`, `when.exit` and `when.completed`. Avoid flat names such as
  `on_complete`. Reject unknown keys and broken references with source locations.
- Validate YAML and build the portal graph before activation. Reject cycles,
  incompatible schemas, invalid entry points and unsafe migrations. Never drop
  fields, orphan a placement or silently remap a stage.
- Share one typed query model across adapters. Bind SQL values and resolve names
  against the active schema. Build GraphQL introspection from the applied version.
- Keep identities, roles and authorization decisions inside Flow. Verify access
  for each operation, including nested selections, counts, filters and events.
- Commit state, history and outbox together. Run external effects after commit.
  Make retries idempotent. Keep system SQL migrations separate from user config
  migrations. Verify changes on real PostgreSQL.

- Keep services optional. Do not require a tenant ID, service registration or
  S3 credentials for the basic installation. Keep threads usable without S3.
- Preserve built-in admin without YAML. Never allow its definition to be changed.
- Test attachment authorization separately for records and messages in all four
  scopes. Never promote private message media to shared record files implicitly.
- Persist manual order on placements. Test concurrent reorders and ensure a
  same-stage reorder never replays stage effects or opens portals.
- Retain an audit history only. Do not expose historical snapshots or rollback.

## SDK and checks

- Use pnpm, strict TypeScript, explicit public types and inferred string literals.
  Use undefined for absent options. Preserve explicit null where the protocol
  means clear. Nuxt reads runtimeConfig and isolates credentials per request.
- Keep checks clean with zero errors and warnings. Run
  `gofmt -l .` (empty output), `go vet ./...`, `go test ./...` and
  `go test -race ./...`. Run PostgreSQL integration tests for persistence changes.
- Use table-driven tests for rules and error paths. Cover concurrency, rollback,
  access boundaries and event replay. Test identical behavior across adapters.
- Once SDK packages exist, run their lint, typecheck and test scripts via pnpm.
  Include compile-time tests for accepted and rejected field and stage names.
- Report exactly what ran and any checks blocked by missing infrastructure.

## Foundation conventions

- Read docs/foundation.md before changing storage or configuration. Use UUIDv7
  for internal entities. Keep display numbers out of foreign keys. No implicit
  text-ID migrations. Never treat a renamed field as permission to drop data.
- Store common identity in flow.records and typed business fields in data.
  Bind SQL arguments, quote validated identifiers and keep DDL transactional.
- Use short package and file names. Group methods by receiver. Put types and
  construction before operations. Split files by responsibility. Avoid
  redundant package prefixes, speculative interfaces and generated scaffolding.
- Keep YAML decoding and file access separate from schema rules. Preserve file,
  line, column and path across includes. Keep validation independent of a DSN.
- Use the standard Go toolchain and commit go.sum. Keep CLI stdout scriptable,
  diagnostics on stderr and integration tests isolated from user databases.
