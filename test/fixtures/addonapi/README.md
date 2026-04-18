# Addon API fixture curation

This directory is reserved for authenticated live payload captures that ground later `httptest` contract coverage.

## Fixture policy

- Capture payloads from the addon `ApiKey` surface only.
- Keep one fixture per endpoint and scenario.
- Redact live secrets, workspace-specific personal data, and tokens before commit.
- Preserve field names, nesting, nullable fields, and representative enum/string values.
- Prefer payloads from stable read-only flows before mutating flow captures.

## Current state

This directory is scaffold-only right now. No authoritative redacted addon API payload captures have been committed yet.

When real captures land, add them here only after redaction and update `manifest.json` in the same change.

## Capture notes

- Use the prototypes under `scripts/` only as capture aids and shape references.
- Do not imply that file transfer belongs to this surface.
- Store companion notes in `specs/001-local-pumble-cli/foundation-notes.md` when a live payload clarifies a request/response contract.
