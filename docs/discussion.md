# Threaded comments and attachments

**Agreed scope.** Use one threaded message model for general chat and record
discussions. Reactions, mentions, pinning, resolution and mixed media are
supported. Field names and moderation policies below are proposals.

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
- Resolve or reopen a root thread. Proposed behavior locks new replies while
  resolved and keeps existing messages readable. This affects only the thread.

## Reply example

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
| `content[].identity` | Required for mention | Stable ID of an accessible identity. |
| `content` | Required ordered list | At least one meaningful part. Text-only, media-only and mixed comments use the same representation. |
| `content[].type` | Required string | Proposed values are text, mention, image, audio, video and file. |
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
