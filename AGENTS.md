# AGENTS

This repository builds a local-first Pumble CLI.

## Product context

- Production implementation language is Go.
- Linux-first support is intentional for v1.
- One saved local profile only. Multi-profile is out of scope.
- Python under `scripts/` is prototype and validation tooling only, not product runtime.

## Integration surfaces

- Addon `ApiKey` surface:
  - config validation
  - discovery
  - DM send
  - channel send
  - channel history/search
  - thread inspection
  - replies
  - reactions
  - message edit/delete
- Session-backed web/file-transfer surface:
  - file download
  - file upload
  - upload token acquisition
  - file-host upload
  - upload finalization
  - final send with attachment

Do not blur these surfaces. Do not imply file transfer is powered by the addon API key alone.

## File-transfer scope

Desktop-app local session storage is the primary session source.
Browser storage is fallback only.

File upload is in scope for exactly:
- channel messages
- channel-thread replies
- direct messages

Treat those as distinct final-send flows during implementation.

## Safety and UX constraints

- Keep the CLI local-first and direct-to-upstream only.
- Preserve explicit message and file references. Do not collapse follow-up actions into opaque tokens if explicit fields are available.
- Preview is required for in-scope messaging mutations.
- Session-backed file upload is a staged live workflow in v1; report stage-specific failures clearly.
- Never imply attached files remain retrievable after message deletion.
- Mention-like body text must be preserved as authored. No local alias expansion inside message bodies.

## Maintainability requirements

When implementing any task slice:
- add or update clear package docs where the package boundary is not obvious
- add or update public code comments for exported types, functions, and non-obvious state machines
- update technical docs in `specs/001-local-pumble-cli/` when implementation materially clarifies command shape, adapter boundaries, staged flows, or diagnostics
- update this `AGENTS.md` when worker-critical implementation context changes

## Preferred structure

- `cmd/pumble-cli/`: entrypoint
- `internal/cli/`: Cobra command wiring
- `internal/core/`: pure use-case and domain logic
- `internal/adapters/`: upstream, filesystem, and session-store I/O
- `internal/platform/paths/`: Linux-first path discovery
- `test/fixtures/`: parser and contract fixtures

## Current source of truth

Primary bundle:
- `specs/001-local-pumble-cli/spec.md`
- `specs/001-local-pumble-cli/plan.md`
- `specs/001-local-pumble-cli/research.md`
- `specs/001-local-pumble-cli/data-model.md`
- `specs/001-local-pumble-cli/contracts/`
- `specs/001-local-pumble-cli/tasks.md`

If implementation diverges materially from those docs, update the docs in the same change.
