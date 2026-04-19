# Session-backed transfer fixture curation

This directory is reserved for authenticated live payload captures for the validated session-backed web and file-host transfer flow.

## Scope

Keep these captures separate from addon API fixtures:

- upload token acquisition
- file-host upload response
- upload finalization
- channel-message final send
- channel-thread reply final send
- direct-message final send
- authenticated file download probes

## Current state

This directory now contains redacted live captures for the validated channel-upload flow:

- upload token acquisition
- file-host upload response
- upload finalization
- channel draft request
- channel final-send request/response

The `get_upload_token_live.json` capture is intentionally preserved as a nearby precursor capture from a separate upload attempt (`Demo2`) because it documents the validated token-acquisition shape. The remaining live channel-upload captures (`Demo3`) come from one coherent later run.

Thread-reply and direct-message final-send payloads are still inferred from the web app flow and are not yet represented by live captures in-tree.

There is not yet a redacted live file-download capture in-tree. Download support was validated during implementation/probing, but the current fixture set grounds only the upload side of the session-backed transfer flow.

When additional live captures land, add them here only after redaction and update `manifest.json` in the same change.

## Source ordering

- Desktop-app local session storage is the primary session source.
- Browser storage is fallback only.
- Note the chosen session source and store type in any fixture metadata or capture notes.

## Current provenance

- `sessionSource`: `desktop`
- `storeType`: `electron-leveldb`
- file download remains validated outside the fixture tree; no redacted live download payload is in-tree yet
