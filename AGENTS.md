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

## Current implementation context

- The repository now has an initialized Go module rooted at `cmd/pumble-cli` with Cobra-based namespace commands and shared global flags.
- The reserved CLI tree now includes the documented leaf command identifiers as placeholders; unsupported trailing tokens under those namespaces should fail as local CLI/config errors.
- The `help` helper is an intentional first-class CLI command in the reserved surface; JSON help envelopes should use `help` or `help <command path>` as the stable `command` identifier.
- JSON-mode CLI failures should preserve the same resolved command identifier format used by success envelopes when it can be inferred from argv, rather than collapsing every failure to the root command identifier.
- Shared CLI foundations live in:
  - `internal/core/auth/` for profile and credential selection
  - `internal/core/alias/` for alias normalization and shorthand ambiguity detection
  - `internal/core/targeting/` for canonical parsing and shared resolution results
  - `internal/core/output/` and `internal/core/errors/` for stable JSON/human output and exit/error contracts
  - `internal/adapters/configstore/` for local JSON persistence with permission enforcement
  - `internal/adapters/addonapi/` for addon `ApiKey` HTTP scaffolding only
- Session-backed file transfer remains intentionally separate from addon API work. Early live-fixture curation is split between:
  - `test/fixtures/addonapi/`
  - `test/fixtures/sessionapi/`
- Those fixture directories are still scaffold-only in this stream; do not assume `T065` is complete until real redacted captures exist in-tree.
- Saved config trust now requires both restrictive mode bits and local-user ownership for the config directory and secret-bearing profile file.
- Saved config trust also rejects symlinked config directories, ancestor paths, and secret-bearing files; local trust is for direct private paths only.
- Secret-bearing saved-profile rewrites must start from an already-private `0600` file; do not rely on post-write chmod to fix a relaxed file.
- Persisted saved API keys are normalized before selection, and alias catalogs must round-trip with derived normalization/shorthand fields intact.
- Alias catalog reads must enforce the same local-only ownership and permission trust model as saved profile reads.
- The repository now carries a checked-in `golangci-lint` v2 config. Keep touched code clean under `golangci-lint run` and update developer docs/workflows when lint expectations change.
- The documented credential override path is `PUMBLE_API_KEY`; `--api-key` remains an explicit invocation override for diagnostics/tests and wins when both are present.
- When adding worker slices, reuse these foundations instead of introducing parallel config, output, or resolution helpers.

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
