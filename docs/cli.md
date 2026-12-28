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
| `migrate status` | Read installed versions as JSON without loading YAML. Integer `engine` is the database layout version and `revision` is the active configuration revision. Both are zero before installation. |
| `migrate plan` | Read current state and print proposed DDL and revision step. This is review output, not an executable SQL script. |
| `migrate apply` | Replan under lock, execute atomically and report the result. An identical request prints No changes. |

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

## Explicit transitions

Both plan and apply accept an optional `--migration <path>`. Supply a
single [transition file](migrations.md#transition-files) relative to the
working directory alongside the complete target configuration in `-c`.
Omit the flag for an initial installation, an engine upgrade or an additive
change. On an older engine, first apply the currently installed YAML alone.
All migration commands require FLOW_API_KEY to be unset.

To try the example, start with the fresh sales database above. Use the ID
printed by create in place of `$id`. The example expects revision 1.

~~~sh
flow migrate status
flow records create sales --set name=Alex --set email=alex@example.org
flow records move "$id" --board sales --version 1 --to processing
flow migrate plan -c examples/migrations/target.yaml --migration examples/migrations/steps.yaml
flow migrate apply -c examples/migrations/target.yaml --migration examples/migrations/steps.yaml
flow records get "$id"
flow migrate status
~~~

The original record now has version 3, contact alex@example.org, source
website and a placement at reviewing. The business status stays processing.
The configuration revision advances to 2. Repeating apply prints No changes.
If a different revision was installed meanwhile, review the actual definition
and prepare a new transition before retrying.

## Trusted record commands

These commands use FLOW_DATABASE_URL and the committed configuration.
They ignore local YAML. Run with trusted database credentials only.
Success prints JSON. Use the returned record id and version for a move.

~~~sh
flow records create sales --set name=Alex --set amount=100 --set verified=false
flow records list sales --stage queue --limit 20
flow records get "$id"
flow records move "$id" --board sales --version 1 --to processing
flow records move "$id" --board sales --version 2 --edge first
~~~

- create accepts an optional --stage or uses the initial stage. Repeat --set
  for distinct fields. JSON literals keep their types. Other input is text.
  To keep numeric-looking text, use `--set 'name="123"'`.
- list returns the selected placement per record. Filter with --stage.
  The default limit is 100, maximum 1000. get returns all active placements.
- move requires --board and --version. Omit --to for a reorder.
  Use one of --before or --after with a placement ID, or --edge first or last.
  A stale version fails. Read the current record before deciding whether to retry.

See [records](records.md) for input rules and transaction boundaries.

Use `flow records edit "$id" --version 2 --set amount=0` to patch one or
more fields. Each --set uses the creation syntax. JSON null clears an optional
field. See [editing](records.md#editing-shared-fields).

## Lifecycle

~~~sh
flow records archive "$id" --version 2
flow records restore "$id" --version 3
~~~

Both commands return id, version and status. Use the returned version for the
next command. The separate `flow records delete ID --version N` command is
irreversible even though the data remains stored. See [lifecycle](records.md#lifecycle).

## Adding a second board

With a newly created sales record at version 1, the following illustrates
[attachment](records.md#one-record-on-two-boards). All three flags are required.

~~~sh
flow migrate apply -c examples/sales/parallel.yaml
flow records attach "$id" --board review --stage incoming --version 1
flow records move "$id" --board review --to checked --version 2
flow records get "$id"
~~~

## Filtering and sorting

~~~sh
flow records list sales --stage queue \
  --where 'record.amount >= 5000 && record.verified' \
  --order=-amount --order name --limit 20
~~~

Repeat --where to require all [expressions](expressions.md). Repeat --order
to sort by additional keys. Use --order=-field for descending order. Both flags
are optional. See [query limits](records.md#query-builder).

## Events

~~~sh
flow events list --name 'stage.*' --board sales --after 0 --limit 20
flow events list --name field.changed --field status
flow events watch --name 'contract.reviewed'
flow events watch --name 'stage.entered' --board sales --stage accepted \
  --consumer sales-export --after 0
~~~

Both commands use FLOW_DATABASE_URL. See [events](events.md) for envelope
fields and delivery semantics. Quote wildcards in the shell.

| Flag | Type and default | Behavior |
| --- | --- | --- |
| --name | String, * | Exact dotted event name, prefix.* or all. |
| --field | Optional key | Match field.changed for this shared field only. |
| --board, --stage | Optional keys | Select a location at emission. |
| --record, --placement, --visit | Optional UUIDs | Select a shared record, placement or portal group. |
| --after | Nonnegative integer | Exclusive cursor. List defaults to zero. Watch defaults to the current tail. Explicit zero replays before following. |
| --limit | List only, integer 1–1000, default 100 | Maximum entries in the JSON array. |
| --consumer | Watch only, optional name | Resume an existing durable reader or create one at the requested position. |

Watch writes one JSON object per line. Ctrl-C cancels the listener. A named
reader acknowledges after writing a line successfully. This does not confirm
downstream processing in a pipe. A failed output stops the reader. Restart
with the same consumer and filter to resume. For acknowledgement after
business processing use the Go handler API.

## Identities and keys

Apply [the access example](../examples/sales/access.yaml) with database
revision 10. The CLI is a trusted server tool. Anyone with the database
connection string can operate as the host. Keep it out of client applications.
FLOW_API_KEY selects a scoped handle when set. Empty or invalid values do
not fall back to host privileges. Migration commands require it to be unset.

~~~sh
flow migrate apply -c examples/sales/access.yaml
issuer=$(flow keys create --name website --service website --delegate reader | jq -er .secret)
session=$(FLOW_API_KEY="$issuer" flow identities login user_519 --ttl 15m | jq -er .secret)
FLOW_API_KEY="$session" flow records list sales
unset issuer session
~~~

Run without shell tracing and protect stdout. Create, rotate and login return
a JSON credential with a one-time secret. See [access](access.md) for scopes,
role validation, expiry, profile semantics and revocation.

| Command | Arguments and output |
| --- | --- |
| keys create | Required --name and --delegate role list. Optional --service and --assign to allow persistent assignment. Returns an issuer. |
| keys get ID | Key UUID. Returns metadata only. |
| keys rotate ID | Active key UUID. Returns the replacement credential. |
| keys revoke ID | Key UUID. Returns the revoked ID. |
| identities login EXTERNAL | Required stable external subject. Optional repeated --set name=value, --set avatar=null or --set 'metadata={"locale":"en"}'. Optional --ttl duration, --assign role list, --scope role list or --empty for zero scope. Returns a session. |
| identities get ID | Identity UUID. Returns the internal profile and roles. |
| identities grant ID | Identity UUID and either --roles list or --clear. Replaces assignments and returns the ID. |

Use comma-separated role lists. Only login accepts an issuer credential.
Other management operations require host access. A trusted host can bootstrap
a direct administrative session with flow identities login EXTERNAL --assign
admin. A service attempting the same operation receives permission denied.

## GraphQL server

~~~sh
flow migrate apply -c examples/sales/access.yaml
flow serve --listen 127.0.0.1:8080
~~~

Serve uses FLOW_DATABASE_URL and the applied configuration. It refuses to
start with FLOW_API_KEY set or a missing migration. Clients supply individual
session keys. The optional --listen flag defaults to 127.0.0.1:8080. Only
POST /graphql is mounted. For remote use terminate TLS at the reverse proxy
and disable response buffering for [subscriptions](graphql.md#events-and-subscriptions).
SIGINT and SIGTERM cancel streams and allow five seconds for shutdown.

## Relations and subtasks

~~~sh
parent=$(flow records create sales --set name=Contract | jq -er .id)
child=$(flow records create sales --parent "$parent" --set name=Review | jq -er .id)
flow records list sales --linked "$parent" --kind children
edge=$(flow relations link "$child" --kind blocks --target "$parent" | jq -er .id)
flow relations list "$parent" --kind blocked_by
flow relations unlink "$edge"
~~~

Parent and target take record UUIDs. Pass --linked and --kind together for
record queries. The relations list command returns canonical links. Optional
--kind selects a direction, --after takes an exclusive link UUID and --limit
defaults to 100 (1–1000). Unlink takes a link UUID. See [relations](relations.md)
for permissions and lifecycle behavior.

## Comments

~~~sh
root=$(flow comments post instance --text 'Can someone review?' | jq -r .id)
flow comments post "replies:$root" --content '[{"type":"text","text":"I can."}]'
flow comments list "replies:$root" --limit 25
flow comments react "$root" --symbol '👍'
flow comments resolve "$root"
~~~

For post and list specify instance, service:NAME, record:UUID, placement:UUID
or replies:UUID. List accepts --after UUID and --limit 1–1000 (default 100).
Post and edit require exactly one of --text and --content. Edit and delete
take a message ID and --version. React and unreact take an ID and --symbol.
Pin, unpin, resolve and reopen take a root ID. See [thread rules](discussion.md).

## Files

~~~sh
ticket=$(flow files upload "card:$record" --name notes.txt --type text/plain --size 5)
printf hello | curl -fsS -X PUT -H 'Content-Type: text/plain' --data-binary @- "$(jq -r .url <<<"$ticket")"
id=$(jq -r .id <<<"$ticket")
flow files confirm "$id"
flow files get "$id"
flow files list "$record" --limit 10
flow files download "$id"
flow files delete "$id"
~~~

Protect ticket output and command logs. For messages replace card:UUID with
the exact comment scope and post the confirmed UUID in --content. Get reads
metadata, download signs a GET URL. List accepts --after UUID and --limit
1–1000 (default 100). Delete is for direct card files. Edit or delete a
comment to detach its media. Schedule `flow files cleanup --limit 100`
without FLOW_API_KEY on a trusted host. See [S3 setup](attachments.md).
