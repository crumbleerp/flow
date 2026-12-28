# Access and delegation

**Implemented in Go and PostgreSQL revision 9.** Flow owns authorization. Authentication happens in the host
application. Service profiles are optional. Use the trusted host for provisioning.

## Built-in administrator

Every instance has one immutable role named `admin` with full access. Omit both
`roles` and `services` for a minimal installation. Custom roles are additive.
Reject any definition of `roles.admin`, even an identical wildcard. Reject
renames, edits and removal through config, migration, GraphQL, CLI and embedded
operations. A failed application leaves all existing grants intact.

The built-in role exists before users log in. It is never assigned merely
because a person is the first to sign in. Only the trusted database host may explicitly grant admin. Inheritance and service defaults cannot include admin.

## Identity profile

The host updates a profile during authenticated sign-in. Login.External identifies the subject. Supply the other fields in Login.Profile. The combined shape is

~~~json
{
  "external": "user_519",
  "name": "Alex Morgan",
  "avatar": "https://example.org/alex.png",
  "metadata": { "locale": "en" }
}
~~~

| Field | Type and omission | Meaning |
| --- | --- | --- |
| `id` | Server-assigned ID | Stable target for mentions, assignment, reactions and authorship. |
| `external` | Required nonempty string | Stable subject within the credential's issuer namespace. Changing it is a separate identity migration. |
| `name` | Optional display string | May change. Never use for identity matching. |
| `avatar` | Optional URL | Host-provided image independent of attachment storage. |
| `metadata` | Optional object | Application data. Exclude from public profiles and permission grants. |

Omitted profile fields preserve existing values on login. Explicit null clears
optional fields. A rename never changes prior mention targets. See
[discussion scopes](discussion.md) for addressing and visibility.

## One application

A team with one application can omit `services` entirely. Here is an access
fragment for a manager who can edit assigned requests and view the design board.

~~~yaml
roles:
  reader:
    boards:
      design: [view]
    records:
      request:
        view: [title, status]
  manager:
    extends: [reader]
    boards:
      inbox:
        allow: [view, edit, move]
        where: 'record.manager == actor.id'
    records:
      request:
        edit: [title]
~~~

Provision a server-side issuer credential once, with an explicit delegation
ceiling. For example, the CLI command below restricts delegation to
the manager role. A missing services section never grants administration.

~~~sh
flow keys create --name website --delegate manager
~~~

1. The host authenticates a user and supplies a stable external subject ID.
2. The server uses its issuer key to request a user key. Flow resolves the
   identity within that issuer’s namespace. The client cannot choose it.
3. Flow combines roles assigned by an administrator, a service default and
   an authorized service assignment. A login can request a subset of these
   grants. Assignment requires a separate explicit delegation permission.
4. Flow intersects current subject grants, issuer limits and requested scope.
   An omitted scope selects the allowed intersection. An empty scope grants
   nothing. An explicitly forbidden role fails issuance.
5. Return a new expiring secret once per session. Reuse the identity and keep
   a distinct key per session. Lookup returns metadata only. Support revocation,
   rotation and expiry. Never put an issuer key in browser runtime config.

An existing key cannot gain scope beyond its issued ceiling. Recheck permissions
for each operation and event delivery, including after role or key revocation.
A user with no grants starts with no access.

## Optional service profiles

A website and a support bot may need different delegation limits or independent
revocation. They still operate on one tenant. If only revocation differs,
separate named keys can suffice.

~~~yaml
services:
  website:
    roles: [reader, manager]
    default: reader
    ttl: 1h
  support:
    roles: [reader]
    ttl: 15m
~~~

To add support, define the profile, validate the referenced roles, review the
configuration plan and apply it. Provision a scoped issuer key bound to support.
The service ID comes from the credential. A request cannot switch profiles.

~~~sh
flow validate
flow migrate plan
flow migrate apply
flow keys create --name support-bot --service support --delegate reader
~~~

Adding the first named profile preserves existing default identities. The same
external ID from another issuer is a different identity unless explicitly linked.
Reject profile removal while credentials still depend on it. Revoke or migrate
them first. A misspelled profile never falls back to the default.

## Field reference

| Path | Type and omission | Meaning and validation |
| --- | --- | --- |
| `roles.<id>` | Optional object | Defines a custom role. The ID admin is reserved. An unknown role reference is an error. |
| `roles.<id>.extends` | String list, default empty | Union inherited grants. Reject missing parents and direct or indirect cycles. |
| `roles.<id>.boards.<id>` | Action list, wildcard or rule, omitted denies | Actions on one pipeline. A pipeline wildcard does not grant global archive, deletion or key management. |
| `…allow` | Required action list in rule form | Actions such as create, view, edit, move. Reject unknown actions and empty strings. |
| `…where` | Boolean expression, omitted unrestricted within the grant | Restricts this grant to matching records. Validate field types and reject unsupported SQL predicates. |
| `roles.<id>.records.<schema>.view` | Field list, default empty | Readable common fields for records accessible through the pipeline. |
| `roles.<id>.records.<schema>.edit` | Field list, default empty | Writable fields. Engine-managed fields reject direct updates. |
| `services` | Map, optional | Each issuer retains its own namespace. No separate service registration. |
| `services.<id>.roles` | Required list for named profiles | Upper limit on delegation. Empty disables delegation. |
| `services.<id>.default` | Role ID, optional | Initial role for a new identity if permitted. Must belong to roles. |
| `services.<id>.ttl` | Positive duration, optional | Maximum user key lifetime. Otherwise use the instance limit. The instance limit is 24h. |

## Combining grants

Evaluate each grant together with its action, field and row restrictions.
Combine qualifying grants for the same action with OR. Intersect the resulting
predicate with the caller filter and key restrictions using AND. Never detach
a predicate from its grant when merging inherited roles.

A manager viewing an unassigned request through design still cannot edit its
title through inbox. Apply access rules in SQL before pagination, sorting and
counts. For writes check the current row and the proposed result so a user
cannot bypass assignment rules by editing the owner. Protect nested fields,
sibling placements, history, attachments, relations and event payloads too.

Automatic assignment beyond a service default remains a proposal.
See [expressions](workflow.md) for the shared predicate language.

## Embedded login

~~~go
issuer, err := app.CreateIssuer(ctx, flow.Issuer{
    Name: "website", Service: "website", Delegate: []string{"reader", "manager"},
})
if err != nil { return err }
session, err := app.WithKey(issuer.Secret).Login(ctx, flow.Login{
    External: subject, Profile: flow.Fields{"name": displayName},
    Scope: []string{"reader"}, TTL: time.Hour,
})
if err != nil { return err }
user := app.WithKey(session.Secret)
~~~

Use [sales access](../examples/sales/access.yaml) for this example. Open the
host with flow.Open and close it on shutdown. WithKey borrows that pool and
stores a digest. Closing a borrowed handle has no effect. An empty secret never
selects host privileges. Only the original database host manages credentials.
Never expose that handle or connection string to untrusted consumers.

- Issuer.Name is a required nonblank label. Delegate is a nonempty list of
  distinct custom role names. Optional Service limits delegation and lifetime.
  Each issuer UUID is a stable namespace even across rotation. The trusted
  host calling Login directly uses a separate default namespace.
- Login.External is required, up to 512 bytes. Profile is a partial object.
  Avatar accepts absolute HTTP(S) URLs. Metadata is replaced as a whole.
  Failed issuance rolls back the profile update. The service default applies
  only on first creation if delegated.
- Issuer.Assign defaults to false. Enabling it permits Login.Assign to add
  delegated roles persistently. Only supply trusted server-side assignments.
  Login.Scope narrows the issued session to distinct assigned roles. Omitting
  it uses all permitted roles. An empty list creates a session with zero roles.
  Login.TTL defaults to the smaller of the service cap and 24 hours. Explicit
  durations must be between one second and that cap. Issuers last until revoked.
- Credential.Secret is returned once. Credential.Key contains ID, Name,
  optional Service, Subject UUID for sessions, Roles ceiling, Assign flag,
  optional Expires and Revoked times. Key(ctx,id) retrieves this metadata.
  Rotate(ctx,id) replaces the secret without changing ID, grants or expiry.
  Revoke(ctx,id) invalidates a key and blocks sessions of a revoked issuer.
- Identity(ctx,id) returns ID, External, Profile and assigned Roles.
  Grant(ctx,id,roles) replaces all assignments. An empty list clears them.
  Explicit admin assignment requires the trusted host and a direct host login
  for an admin session. Issuers can never delegate admin.

## Record sessions

Pass the user secret to app.WithKey(secret) and call the usual record methods.
Keys are checked on each operation. Expiration, revocation of the session or
issuer and invalid secrets produce ErrKey. The original host retains direct
database access. A user operation records the identity UUID as its actor.

The role names on a session are an upper bound. Removing an assignment or
narrowing a service takes effect on the next transaction. Granting a different
role requires another login to use it. Updating the definition of an existing
role changes its permissions immediately. Each inherited role retains its own
board predicate and field lists. For example the sales manager can see the
name of a lead worth 1000 through reader but cannot see its amount or edit it.

- view exposes placement metadata and the matching role's view fields. Get
  merges visible placements, hides inaccessible review branches and returns
  ErrMissing when the record is invisible. List projects only its board.
  Filters and sort keys require visibility on the selected rows before LIMIT.
  An entirely forbidden board or query field returns ErrDenied.
- create requires editable fields for every supplied value and checks the
  created row with defaults and again after workflow actions. The caller must
  be able to see the result. An unauthorized result rolls back the command.
- edit requires a visible placement with edit grants covering every patched
  field. Each contributing rule must match before and after the change.
- move includes reordering and requires a visible source and visible anchors.
  attach requires an existing visible record and permission on the target.
  Both check their rule again after configured effects. Automatic transitions
  and portal actions execute as trusted workflow definitions. They do not grant
  direct access to another placement.
- Archive, restore and delete affect all placements. Only admin or the database
  host can perform these operations. Credential administration is host-only.

The link action authorizes [relation changes](relations.md#access-and-lifecycle)
on a visible record. Check it independently at both endpoints. A board wildcard
includes link. The edit action alone cannot modify relationships.

Optional [discussion grants](discussion.md#grants-and-events) use
`roles.<role>.chat: [instance, service]` and the board action `discuss`.
Omission grants no additional access. Board wildcards include discuss.

The board action `files` grants card file operations together with `view`
on the same active placement. It accepts the same row predicates as other
board actions. Message attachments use discussion access independently.
See [files.yaml](../examples/sales/files.yaml).
