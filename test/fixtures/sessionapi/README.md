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

This directory is scaffold-only right now. No authoritative redacted session-backed transfer payload captures have been committed yet.

When real captures land, add them here only after redaction and update `manifest.json` in the same change.

## Source ordering

- Desktop-app local session storage is the primary session source.
- Browser storage is fallback only.
- Note the chosen session source and store type in any fixture metadata or capture notes.
