# Flow CLI

**Implemented.** Build with Go 1.26.3 or later from the repository root.
Use a dedicated PostgreSQL 18 database for migration commands only.

~~~sh
go build -o ./bin/flow ./cmd/flow
./bin/flow validate -c examples/sales/flow.yaml
~~~

Expected output is `Valid configuration (version 1, schemas: 1, boards: 1)`.
Use `--config` or `-c` to override the default `flow.yaml` in the current
directory. All commands reject extra positional arguments. Successful output
goes to stdout. Errors go to stderr and exit with status 1.

| Command | Behavior |
| --- | --- |
| `validate` | Load includes and check the [schema and board rules](configuration.md) offline. |
| `migrate plan` | Read current state and print proposed DDL and revision step. This is review output, not an executable SQL script. |
| `migrate apply` | Replan under lock, execute atomically and report the result. An identical definition prints No changes. |

Supply `FLOW_DATABASE_URL` in the process environment. Use a PostgreSQL
connection URI or pgx connection string. There is no default or CLI secret flag.
A missing variable fails before connecting. With a local development database
and authentication configured outside the URI, run

~~~sh
export FLOW_DATABASE_URL=postgres://localhost/flow
./bin/flow migrate plan -c examples/sales/flow.yaml
./bin/flow migrate apply -c examples/sales/flow.yaml
~~~

See [migration limits](migrations.md) before changing an existing definition.
For example, removing an indexed field first fails offline validation. Removing
both the field and its index then fails the migration safety check.
