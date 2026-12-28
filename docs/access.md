# Access and delegation

**Design stage.** Flow owns authorization. Authentication happens in the host
application. Service profiles are optional. The following key names, CLI syntax
and fallback rules are proposals.

## Built-in administrator

Every instance has one immutable role named `admin` with full access. Omit both
`roles` and `services` for a minimal installation. Custom roles are additive.
Reject any definition of `roles.admin`, even an identical wildcard. Reject
renames, edits and removal through config, migration, GraphQL, CLI and embedded
operations. A failed application leaves all existing grants intact.

The built-in role exists before users log in. It is never assigned merely
because a person is the first to sign in. Bootstrap of the initial administrator
is a separate open decision. Proposed safeguard: disallow inheriting admin or
using it as a service default. Only explicit administrative assignment grants it.

## Identity profile

The host updates a profile during authenticated sign-in. The proposed shape is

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
    pipelines:
      design: [view]
    records:
      request:
        view: [title, status]
  manager:
    extends: [reader]
    pipelines:
      inbox:
        allow: [view, edit, move]
        where: 'record.manager == actor.id'
    records:
      request:
        edit: [title]
~~~

Provision a server-side issuer credential once, with an explicit delegation
ceiling. For example, the proposed CLI command below restricts delegation to
the manager role. A missing services section never grants administration.

~~~sh
flow keys create --name website --delegate manager
~~~

1. The host authenticates a user and supplies a stable external subject ID.
2. The server uses its issuer key to request a user key. Flow resolves the
   identity within the default issuer namespace. The client cannot choose it.
3. Flow combines roles assigned by an administrator, matched YAML rules and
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
A user with no grants starts with no access. The first local administrator's
bootstrap mechanism remains open.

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
flow plan
flow apply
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
| `roles.<id>.pipelines.<id>` | Action list, wildcard or rule, omitted denies | Actions on one pipeline. A pipeline wildcard does not grant global archive, deletion or key management. |
| `…allow` | Required action list in rule form | Actions such as create, view, edit, move. Reject unknown actions and empty strings. |
| `…where` | Boolean expression, omitted unrestricted within the grant | Restricts this grant to matching records. Validate field types and reject unsupported SQL predicates. |
| `roles.<id>.records.<schema>.view` | Field list, default empty | Readable common fields for records accessible through the pipeline. |
| `roles.<id>.records.<schema>.edit` | Field list, default empty | Writable fields. Engine-managed fields reject direct updates. |
| `services` | Map, optional | Absent or empty uses a default issuer namespace. No separate service registration. |
| `services.<id>.roles` | Required list for named profiles | Upper limit on delegation. Empty disables delegation. |
| `services.<id>.default` | Role ID, optional | Initial role for a new identity if permitted. Must belong to roles. |
| `services.<id>.ttl` | Positive duration, optional | Maximum user key lifetime. Otherwise use the instance limit. The numeric default is undecided. |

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

Identity assignment rule syntax and initial key bootstrap are pending decisions.
See [expressions](workflow.md) for the shared predicate language.
