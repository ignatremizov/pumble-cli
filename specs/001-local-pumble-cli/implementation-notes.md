# Implementation Notes

## Live fixture status

The repository now includes redacted live captures for:

- addon `getChannel`
- addon `listMessages`
- session-backed channel upload:
  - `getUploadToken`
  - file-host byte upload
  - `completeUpload`
  - draft creation
  - final channel message send

These captures live under:

- `test/fixtures/addonapi/`
- `test/fixtures/sessionapi/`

## Session-backed upload confidence

Validated end-to-end:

- channel-message upload through the web/session surface

Implemented but still inferred from the web app flow:

- thread-reply upload final-send request shape
- direct-message upload final-send request shape

Those inferred paths are isolated in:

- `internal/adapters/sessionapi/upload_thread_reply.go`
- `internal/adapters/sessionapi/upload_direct_message.go`

so future live validation can tighten them without changing the CLI surface or core staged upload model.

## Message-body invariants

Authored message text remains intentionally pass-through:

- no local alias expansion inside the body
- no local mention canonicalization
- no local mention validation
- no notification guarantees

That invariant applies to:

- DM send
- DM-group send
- channel send
- reply
- file-upload final sends
