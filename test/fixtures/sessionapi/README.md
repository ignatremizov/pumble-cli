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

Thread-reply and direct-message final-send payloads are still inferred from the web app flow and are not yet represented by live captures in-tree.

When additional live captures land, add them here only after redaction and update `manifest.json` in the same change.

## Source ordering

- Desktop-app local session storage is the primary session source.
- Browser storage is fallback only.
- Note the chosen session source and store type in any fixture metadata or capture notes.
