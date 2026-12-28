# Threaded comments and attachments

**Implemented in revision 8.** Use one threaded message model for general chat and record
discussions. Text and mention parts work without storage. Media parts and uploads are planned for the S3 adapter.

## Scope

Every root has exactly one scope. A reply supplies its parent and inherits
the root scope. A thread cannot change scope by editing a message.

| Root scope | Target | Audience |
| --- | --- | --- |
| `instance` | No ID | Users with instance chat access |
| `service` | Configured service ID | Users authorized for that service chat |
| `record` | Record ID | Users with discussion access to the shared card |
| `placement` | Placement ID | Users with discussion access to that specific process |

One general chat per instance and one per configured service. With services
omitted, instance chat remains available. A missing service target fails
rather than posting to the instance. Chats never require a synthetic record.
Require explicit scope on a root to avoid publishing a private note by mistake.

~~~json
{
  "scope": { "type": "service", "id": "support" },
  "content": [{ "type": "text", "text": "Who is on call today?" }]
}
~~~

## Thread actions

- A reaction belongs to an identity and a message. Adding the same symbol twice
  is idempotent. Removing it affects only that identity’s reaction.
- Resolve an @username through the host identity directory at composition time.
  Store the stable Flow identity ID in a mention part. Reject ambiguous matches.
  Never grant read access by mentioning someone. The directory lookup contract
  is open. Display names need not be unique.
- Pin a thread in its own scope. Pinning a private thread cannot surface it
  on the record or in general chat.
- Resolve or reopen a root thread. Resolving locks new replies while
  resolved and keeps existing messages readable. This affects only the thread.

## Planned media example

A reviewer replies to a comment with text, an annotated image and a document.
The client has already uploaded both objects. The order of parts matters.

~~~json
{
  "parent": "c12",
  "content": [
    { "type": "text", "text": "Please review the highlighted clause." },
    { "type": "image", "attachment": "a13" },
    { "type": "text", "text": "The full agreement follows." },
    { "type": "file", "attachment": "a14" }
  ]
}
~~~

| Field | Type and omission | Behavior |
| --- | --- | --- |
| `scope.type` | Required for roots | Select exactly one scope from the table above. |
| `scope.id` | Required except for instance | Must match the selected resource type. Omit for instance. |
| `parent` | Optional comment ID | Omit for a root. Replies omit scope. Reject cross-scope parents and reparenting. |
| `content[].identity` | Required for mention | Existing Flow identity UUID. No profile is returned. |
| `content` | Required ordered list | At least one meaningful part. Text-only, media-only and mixed comments use the same representation. |
| `content[].type` | Required string | text or mention. Other values are rejected until media support ships. |
| `content[].text` | Required for text | Reject whitespace-only text and an attachment on the same part. |
| `content[].attachment` | Required for media | A ready, authorized attachment ID. Never accept an arbitrary bucket key. |

Flow assigns the comment ID, actor and timestamps. A top-level query pages
roots. Each node exposes a reply count and a separate cursor for direct replies.
Load deeper branches on demand. Apply access checks before counting replies.
Deleting a parent with replies leaves a placeholder that retains the branch
structure and hides the original content. Edits preserve the parent.

**Visibility example.** A record exists in sales and legal. Legal adds an
internal review thread scoped to its placement. A sales-only reader must
receive neither the thread nor its count, events or media links. See [attachments](attachments.md) for uploads, downloads and cleanup.

## Using threads

~~~go
root, err := app.Post(ctx, flow.Post{
    Scope: flow.Scope{Type: "record", ID: string(card.ID)},
    Content: []flow.Part{{Type: "text", Text: "Ready for review?"}},
})
if err != nil { return err }
replies, err := app.Comments(ctx, flow.Comments{Parent: root.ID, Limit: 25})
~~~

Use canonical lowercase UUIDs. Comments takes either Scope for roots or
Parent for direct replies. After is an exclusive comment UUID in ascending
order. Limit defaults to 100 when zero, range 1–1000. A post or edit needs
1–64 parts with at most 65536 bytes of text in total. Mixed scope and parent,
empty content and unknown parts fail with ErrComment.

Each Comment has an immutable UUIDv7 id, scope, root UUID, optional parent UUID,
actor (identity UUID or trusted database user), created timestamp and ordered
content. Replies counts direct children including deleted placeholders.
Version starts at 1. EditComment(ctx,id,version,parts) replaces all content.
DeleteComment(ctx,id,version) clears content and reactions and sets deleted.
Stale versions fail with ErrConflict. Deleted messages retain their location.
Pin(ctx,id,bool) and Resolve(ctx,id,bool) set root flags pinned and resolved,
both initially false. State changes increment the comment version. Repeating
the same flag is a no-op. Only authors and admins can change their messages
or moderate their roots. A resolved root rejects replies with ErrResolved.

React(ctx,id,symbol,add) adds or removes the caller's symbol (1–32 Unicode
code points, nonblank). Reactions hold symbol, positive count and mine
(boolean for this actor). They leave the version unchanged. All mutations
return the resulting Comment. No mutation changes the card version.

## Grants and events

See [discussion.yaml](../examples/sales/discussion.yaml). Optional role.chat
lists instance and/or service once each. Both grant chat access and events.
Service access requires a session issued for that exact configured service.
Removing a service with threads requires a migration. Card discussions need
view and discuss on the same active placement. Private placement threads
require those permissions on that exact run. Events also require events on
that board. Archiving hides both scopes. Completed placements stay private
and inaccessible. Admin can access all live scopes.

Changes emit comment.created, comment.edited, comment.deleted,
comment.reacted, comment.unreacted, thread.pinned, thread.unpinned,
thread.resolved or thread.reopened. The comment UUID is on the envelope.
Payload contains scope type, target ID (empty for instance), root and version.
No text or mention is copied to the outbox. Repeated reactions emit nothing.
