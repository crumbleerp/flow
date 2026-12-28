# Attachments

**Agreed scope.** A record owns a collection of files independently of its
comments. Messages in all four discussion scopes may contain ordered media.
Both use the optional S3-compatible adapter bundled with Flow. The proposed
link model and API examples below are design targets.

## Choosing the owner

| Owner | Example | Where the file appears |
| --- | --- | --- |
| Record | Signed contract for the shared card | The record’s attachment list, regardless of the current stage |
| Message | A marked-up draft in a legal reply | Only inside the authorized message thread |

The same record in two pipelines has one file collection. Portals never copy
objects. Record visibility plus file permissions govern listing and download.
Message media inherit the thread scope, including for instance and service
chats that have no record. Never aggregate comment files into the card list.

## Card example

~~~ts
const files = flow.record(id).attachments
const contract = await files.create(file)
const page = await files.get()
await files.delete(contract.id)
~~~

The first operation can run before any comment exists. It returns a ready
attachment after upload confirmation. Removing a card attachment removes only
that link. Deleting a comment cannot remove an independently attached contract.
A private message file ID cannot be submitted as a card attachment to widen
its audience. Sharing across scopes would require a separate authorized action.

| Metadata | Type and producer | Meaning |
| --- | --- | --- |
| `id` | Flow ID, required | Opaque reference. Possession alone never grants download. |
| `name` | Required display string | Original filename for presentation, never the object key. |
| `type` | Confirmed media type | Used to validate media parts on comments. |
| `size` | Confirmed integer bytes | Available once verified. |
| `author` | Identity ID from authenticated context | Uploader, independent of the record creator. |
| `state` | Server-managed pending or ready | Only ready attachments appear in ordinary lists. |

Proposed retention: archive preserves file links for restore. Terminal soft
deletion hides files from ordinary reads and retains references for audit.
Do not treat a hidden record as an abandoned upload. Physical retention policy
is still open. Emit attachment events only for committed changes.

## Storage in the Flow image

~~~yaml
storage:
  s3:
    endpoint: https://objects.example.org
    region: eu-west-1
    bucket: flow
    prefix: attachments/
~~~

| Field under `storage.s3` | Proposed contract |
| --- | --- |
| `endpoint` | Optional URL for a compatible provider. Omit for the regional provider endpoint. |
| `region` | Nonempty region string when enabled. |
| `bucket` | Required existing bucket name when enabled. |
| `prefix` | Optional object prefix, proposed default attachments/. |

Supply credentials through the server runtime. No credentials in workflow YAML,
GraphQL results or the browser. The external bucket remains operator-managed.
Omitting the entire block disables attachment operations. Distinguish this
from invalid partial configuration, which should fail validation, and a
temporary outage, which should leave text and existing thread structure readable.

## Proposed lifecycle

1. Authorize the selected record or message scope. Allocate a pending
   attachment and an opaque object key with a short-lived upload URL.
2. Confirm that the object exists and verify the declared size and type before
   marking it ready. Reject a mismatched or expired upload.
3. In PostgreSQL, commit the owner link, any new comment, history and event
   together. If one part fails validation, reject the whole comment.
4. Authorize each download before issuing a temporary URL. Keep object URLs
   out of stored comment bodies and replayable event payloads.
5. Reconcile abandoned uploads and unreferenced objects after a grace period.
   Recheck references before cleanup. A database rollback cannot undo S3 I/O.

Without S3, text replies work. Adding a card file or mixed comment returns
a proposed `ATTACHMENTS_DISABLED` error without saving a partial message.
If storage is later removed, preserve metadata and render media unavailable.
Upload size limits, accepted formats, retention and moderation permissions
remain open.

## S3 transport

The adapter signs a PUT for ten minutes with the exact Content-Length
and Content-Type. Send raw bytes. The server reads the first 512 bytes,
checks the returned length and type and uses an ETag-conditional server-side
copy into a private ready key. Reusing the PUT link can only affect staging.
GET URLs expire in five minutes and request attachment disposition. Keep
the bucket private. Grant the backend GetObject, PutObject and DeleteObject
on both pending/ and ready/ below the configured prefix. For browser uploads
configure bucket CORS for the application origin, PUT and Content-Type.

## Embedded operations

Use `flow.OpenWithStorage(ctx, url, flow.Credentials{Access: access, Secret: secret})`.
Token optionally supplies a temporary session token. The CLI uses
FLOW_S3_ACCESS_KEY, FLOW_S3_SECRET_KEY and optionally FLOW_S3_SESSION_TOKEN.
Never put credentials in YAML. Missing storage returns ErrDisabled, missing
runtime credentials for signing return ErrStorage. Partial credentials fail
at startup. Existing discussions remain readable with no credentials.

~~~go
ticket, err := app.Upload(ctx, flow.Upload{
    Scope: flow.Scope{Type: "card", ID: string(card.ID)},
    Name: "notes.txt", Type: "text/plain", Size: 5,
})
~~~

PUT the five bytes of hello to ticket.URL with Content-Type text/plain.
Call Confirm(ctx, ticket.ID) as the uploader. Repeating confirm returns
the same File. Files(ctx, card.ID, after, limit) returns confirmed direct
files in ascending UUID order. Use an empty after for the first page,
then the last file ID. Limit 1–1000 defaults to 100 for zero. Download(ctx,
file.ID) returns a Ticket with ID and URL after checking current access.
DeleteFile(ctx, file.ID) removes a direct file for its author or admin.
Archive hides links until restore. Terminal deletion preserves them for audit.
Existing signed URLs remain valid until expiry. File operations do not
change card versions. File state is implicit in the operation result.

Upload requires a filename of 1–255 bytes without path separators, size
1–104857600 bytes and a lowercase MIME type without parameters. Use a type
recognized by Go's http.DetectContentType, or application/octet-stream for
opaque files. Signature checks are not malware scanning. A mismatch returns
ErrFile. Upload URLs require the original size and type. The application
must protect both kinds of signed URLs as temporary credentials.

## Message media

Use the exact instance, service, record or placement scope of the intended
thread in Upload. Confirm verifies the file but does not publish it. Supply
its ID in a Part with type image, audio, video or file. File accepts any
verified MIME type, the other three require a matching MIME category.
Omit text and identity on media parts. An uploader can bind the ID once,
to one comment. Duplicates, mixing scopes, card IDs and mismatched types
abort the entire message transaction. Reactions and text editing cannot
grant file access. Only discussion participants can request downloads.

Editing can retain existing parts or bind new ones. Omitting a previous
file detaches it, as does deleting the message. A file event includes the
comment ID and follows the same permissions as that message. With storage
disabled, mixed posts fail as a unit. Existing comments retain their IDs
and content references. Text-only posting continues to work.

## Cleanup

Schedule Cleanup(ctx, limit) from the trusted host. The default batch is
100 rows, range 1–1000. The result counts processed reservations, including
staging-only cleanup. Flow waits at least 24 hours after PUT expiry before
deleting staging keys. It deletes the final object only for abandoned
reservations, unclaimed message uploads older than 24 hours or files detached
more than 24 hours ago. Archived and terminal records retain linked files.
Each row is locked and rechecked before deletion. Repeat after an outage.
There is no built-in schedule. Configure noncurrent version expiration
separately for versioned buckets.
