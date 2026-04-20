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
Channel-message upload is grounded by validated request/response traces.
Thread-reply and direct-message upload final-send request shapes are still inferred and intentionally isolated in `internal/adapters/sessionapi/`.

## Safety and UX constraints

- Keep the CLI local-first and direct-to-upstream only.
- Preserve explicit message and file references. Do not collapse follow-up actions into opaque tokens if explicit fields are available.
- Preview is required for addon-backed messaging mutations that support preview. Session-backed `file upload` remains a staged live-only workflow in v1.
- Session-backed file upload is a staged live workflow in v1; report stage-specific failures clearly.
- Never imply attached files remain retrievable after message deletion.
- Mention-like body text must be preserved as authored. No local alias expansion inside message bodies.
- Mention-like body text must also avoid local mention validation/canonicalization and must not promise any notification side effects.

## Maintainability requirements

When implementing any task slice:
- add or update clear package docs where the package boundary is not obvious
- add or update public code comments for exported types, functions, and non-obvious state machines
- update technical docs in `specs/001-local-pumble-cli/` when implementation materially clarifies command shape, adapter boundaries, staged flows, or diagnostics
- update this `AGENTS.md` when worker-critical implementation context changes

## Current implementation context

- The repository now has an initialized Go module rooted at `cmd/pumble-cli` with Cobra-based namespace commands and shared global flags.
- The reserved CLI tree now includes the documented leaf command identifiers as implemented commands; unsupported trailing tokens under those namespaces should fail as local CLI/config errors.
- The `help` helper is an intentional first-class CLI command in the reserved surface; JSON help envelopes should use `help` or `help <command path>` as the stable `command` identifier.
- JSON-mode CLI failures should preserve the same resolved command identifier format used by success envelopes when it can be inferred from argv, rather than collapsing every failure to the root command identifier.
- Shared CLI foundations live in:
  - `internal/core/auth/` for profile and credential selection
  - `internal/core/alias/` for alias normalization and shorthand ambiguity detection
  - `internal/core/targeting/` for canonical parsing and shared resolution results
  - `internal/core/output/` and `internal/core/errors/` for stable JSON/human output and exit/error contracts
  - `internal/adapters/configstore/` for local JSON persistence with permission enforcement
  - `internal/adapters/addonapi/` for the implemented addon `ApiKey` adapter surface used by discovery, messaging, thread inspection, reactions, and message mutation flows
- Session-backed file transfer remains intentionally separate from addon API work. Early live-fixture curation is split between:
- Session-backed file transfer is no longer placeholder-only. The active implementation now lives in:
  - `internal/core/files/{session_resolution,download,local_input,upload*}.go`
  - `internal/adapters/sessionstore/` for desktop/browser session extraction
  - `internal/adapters/sessionapi/` for upload token, upload bytes, finalize, and final-send request shaping
  - `internal/adapters/filehost/download.go` for authenticated file retrieval
- Session-backed file transfer still reports `sessionSource` separately from `credentialSource` in JSON output.
- Desktop/browser session resolvers may surface upload-only or download-only local capability; do not require cookies for upload-only paths or auth/workspace state for download-only paths when choosing a session source.
- Sessionstore payload selection must keep workspace-scoped state aligned with the resolved token claims; do not merge unrelated workspace blobs into one synthetic session.
- `file download` and `file upload` are implemented command paths now; `file upload` is live-only in v1 and must surface stage-specific diagnostics using `details.uploadStage` once control has passed into the staged upload service; pre-service local validation can still fail without an `uploadStage`.
- `file upload` uses `--channel-target` for alias-backed channel uploads so DM target resolution can keep `--target`.
- Session-backed file transfer remains intentionally separate from addon API work. Early live-fixture curation is split between:
  - `test/fixtures/addonapi/`
  - `test/fixtures/sessionapi/`
- Those fixture directories now contain real redacted captures for validated addon and channel-upload flows. Do not imply that thread-reply or direct-message upload final-send traces are live-validated yet.
- Saved config trust now requires both restrictive mode bits and local-user ownership for the config directory and secret-bearing profile file.
- Saved config trust also rejects symlinked config directories, ancestor paths, and secret-bearing files; local trust is for direct private paths only.
- Secret-bearing saved-profile rewrites must start from an already-private `0600` file; do not rely on post-write chmod to fix a relaxed file.
- Persisted saved API keys are normalized before selection, and alias catalogs must round-trip with derived normalization/shorthand fields intact.
- Alias catalog reads must enforce the same local-only ownership and permission trust model as saved profile reads.
- The repository now carries a checked-in `golangci-lint` v2 config. Keep touched code clean under `golangci-lint run` and update developer docs/workflows when lint expectations change.
- The documented credential override path is `PUMBLE_API_KEY`; `--api-key` remains an explicit invocation override for diagnostics/tests and wins when both are present.
- An explicitly empty `--api-key` still counts as an explicit override and must suppress `PUMBLE_API_KEY` fallback.
- `config init`, `config show`, `config validate`, and `alias add|update|list|remove` are implemented command paths now; do not treat them as placeholders in later worker slices.
- `message send-dm`, `message send-dm-group`, and `message send-channel` are implemented command paths now; do not treat them as placeholders in later worker slices.
- `config init` supports interactive one-line API-key input or `--saved-api-key` for non-interactive setup, and it may also persist a diagnostic `--api-base-url`.
- Interactive config-init input is only valid when `--saved-api-key` is omitted; an explicitly empty `--saved-api-key` must fail locally.
- `config show` and `config validate` must keep credential-source reporting explicit while never printing the secret value itself.
- `config show` must tolerate an absent saved profile/config directory and still return visible empty-state paths instead of failing early.
- `config validate` is currently a local validation of active credential selection plus addon-request construction readiness; it does not claim a remote permission or reachability probe.
- For addon-backed non-config commands, env/flag credential override must not discard trusted saved `apiBaseURL` metadata when a saved profile exists.
- Alias CRUD must preserve canonical-ID precedence, meaning syntactically valid canonical user/channel identifiers win before alias lookup.
- Alias rename conflicts should fail as direct local alias-validation errors, and alias metadata timestamps should only change for entries that actually changed.
- No-op alias updates should keep `UpdatedAt` unchanged.
- Alias update must reject conflicting selector pairs like `--user-id` with `--email` or `--channel-id` with `--channel-name`.
- Saved profile and alias catalog trust checks must require regular locally owned files; sockets, devices, FIFOs, and other non-regular files are not valid trusted config inputs.
- When adding worker slices, reuse these foundations instead of introducing parallel config, output, or resolution helpers.
- Discovery/history foundations now live in:
  - `internal/core/discovery/` for visibility-scoped user and conversation list/lookup results
  - `internal/core/messaging/{history,search,inspect}.go` for channel-only history/search plus explicit message-reference shaping
  - `internal/core/files/inspect.go` for visible file/attachment shaping used by message inspection
- `/listUsers` enrichment is best-effort for conversation listing. Channel discovery must stay usable when visible-user enrichment is unavailable, and DM/DM-group rows may degrade to participant IDs instead of display metadata in that case.
- Thread inspection foundations now live in:
  - `internal/core/threads/get.go` for root/reply thread shaping with explicit relationship preservation
  - `internal/adapters/addonapi/threads.go` for the documented `/fetchMessage` and `/fetchThreadReplies` addon endpoints
- Messaging-send foundations now also live in:
  - `internal/core/messaging/{body,preview,send_dm,send_dm_group,send_channel,reply}.go` for authored-text preservation, preview/live send use cases, and explicit target/result shaping
  - `internal/core/reactions/service.go` for explicit message-reference reaction add/remove flows
  - `internal/adapters/addonapi/{dm,dm_group,channel_send,reply,reactions}.go` for the documented addon send/reply/reaction endpoints
- Direct-message `--target` resolution should prefer canonical parsing first, then local alias resolution, then visible-user lookup.
- Channel-send `--target` resolution should prefer canonical/alias-backed target resolution first and always collapse to one canonical visible-channel selector before `/sendMessage`.
- `message send-dm-group` accepts only one homogeneous recipient kind per invocation (`--email` or `--user-id`) and rejects duplicates before mutation.
- `message reply`, `reaction add`, and `reaction remove` are implemented command paths now; they require explicit `--message-id` plus channel context and must not silently infer message targets from history/search output.
- `thread get` is an implemented command path now; it must preserve the root message reference and set each reply's `threadRootMessageId` explicitly instead of depending on callers to infer thread relationships.
- `message edit` and `message delete` are implemented command paths now; both resolve one visible channel first, act on one explicit message reference, and must not imply anything about file retention after a delete succeeds.
- Authored message text for DM, DM-group, channel-send, and reply flows must remain byte-for-byte as entered aside from blank-body validation; do not add local alias expansion or mention canonicalization inside the body.
- The addon API discovery surface is now grounded against the generated addon OpenAPI at `/api-docs`, including `/listUsers`, `/listChannels`, `/getChannel`, `/listMessages`, and `/searchMessages`.
- `message history` and `message search` are intentionally channel-scoped only in v1. Do not imply DM history/search or workspace-wide search.
- Discovery and inspection outputs are visibility-scoped. They reflect only the subset exposed to the configured API key and must preserve explicit message and file references rather than opaque local handles.
- Real redacted live captures now exist under `test/fixtures/addonapi/` and `test/fixtures/sessionapi/`; keep future adapter and contract tests aligned with those captures and update the manifests when new ones land.
- The current session-transfer fixtures ground the upload path only. File download behavior was validated during implementation/probing, but there is not yet a matching redacted live download capture in-tree; do not overstate that provenance in contracts or docs.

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
