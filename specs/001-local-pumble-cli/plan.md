# Implementation Plan: Local Pumble API CLI

**Branch**: `[001-local-pumble-cli]` | **Date**: 2026-04-18 | **Spec**: `/specs/001-local-pumble-cli/spec.md`  
**Input**: Feature specification from `/specs/001-local-pumble-cli/spec.md`

## Summary

Build a single-binary Go CLI that talks directly to two Pumble-owned integration surfaces:

- the documented addon `ApiKey` API for configuration validation, discovery, direct messaging, channel messaging, channel history/search, thread inspection, replies, reactions, and single-message edit/delete
- the separately validated session-backed web/file-transfer flow for upload, plus the same session-backed auth split for implemented file download behavior

The design keeps one saved local profile, deterministic alias resolution, explicit message and file references, preview-first messaging-mutation workflows, and stable `--json` output. Existing Python scripts under `/scripts` remain prototype and validation tooling only; they inform adapter behavior but are not part of the production runtime stack.

## Technical Context

**Language/Version**: Go 1.24  
**Primary Dependencies**:
- `github.com/spf13/cobra` for the command tree and consistent flag handling
- `modernc.org/sqlite` for pure-Go reads of browser and desktop SQLite-backed session stores
- `github.com/syndtr/goleveldb/leveldb` for Electron local storage access
- `github.com/golang/snappy` for Firefox local-storage payload decoding
- Go standard library (`net/http`, `encoding/json`, `os`, `path/filepath`, `testing`, `httptest`, `mime`, `io`)
**Storage**: Local JSON files under the XDG config directory, plus local filesystem reads for upload inputs and download destinations  
**Testing**: `go test`, table-driven unit tests, `httptest` adapter tests, fixture-driven contract tests, and separately documented manual live-validation checks outside the in-tree automated suite  
**Target Platform**: Linux desktop environments first, intentionally aligned with the current validated user environment; session-source discovery remains structured so macOS/Windows support can be added later without changing the CLI contract  
**Project Type**: Single Go CLI binary  
**Performance Goals**:
- local-only commands complete in under 150 ms on a warm filesystem
- non-transfer remote commands add minimal CLI overhead beyond Pumble latency and target sub-2 s p95 in normal network conditions
- file transfer streams bytes instead of buffering full files in memory
**Constraints**:
- direct-to-upstream only; no hosted middleware, MCP bridge, or proxy
- one saved local profile only; multi-profile is out of scope
- all confirmed in-scope remote-mutating messaging actions must support preview or dry-run; session-backed file upload remains a staged live workflow in v1
- persisted credentials require `0700` directory permissions and `0600` secret-bearing files
- desktop-app local session storage is the primary file-transfer session source; browser storage is fallback
- existing Python scripts are validation utilities, not shipping runtime dependencies
**Scale/Scope**:
- one local operator, one workspace profile, one command invocation at a time
- channel-scoped inspection/search only; no generic DM history/search
- explicit support for file upload in channel messages, channel-thread replies, and direct messages

## Constitution Check

### Pre-design Gate

- **I. Local-First Operation**: PASS. The plan keeps all command flows local and talks only to official Pumble-owned upstream surfaces.
- **II. Human-Centric CLI Contract**: PASS. The design includes stable subcommands, dry-run support, structured `--json`, and actionable exit/error semantics.
- **III. Alias Resolution Is a First-Class Feature**: PASS. Alias persistence and deterministic resolution are part of the core design instead of a thin add-on.
- **IV. Testable Adapters and Pure Core Logic**: PASS. Remote access, session-store reads, and filesystem persistence are adapter boundaries around pure resolution and action logic.
- **V. Minimal Surface, Incremental Delivery**: PASS with sequencing constraint. The feature scope is broad, so implementation must land in layered slices that reuse the same target-resolution, output, and transport primitives instead of shipping isolated command implementations.

### Post-design Re-check

- **Local-first** remains satisfied by splitting addon API access from session-backed file-transfer access without introducing new hosted components.
- **Human-centric CLI** remains satisfied by a shared result envelope, explicit reference objects, and a single command grammar for preview/live/JSON behavior.
- **Alias-first** remains satisfied by a dedicated alias catalog and resolution pipeline that runs before mutation but after canonical-ID detection.
- **Testable adapters** remain satisfied by pure use-case packages and small adapter interfaces for addon API, session-backed web API, file host, session discovery, and config storage.
- **Incremental delivery** remains satisfied by the phased implementation plan below; no constitution violation requires justification.

## Project Structure

### Documentation (this feature)

```text
specs/001-local-pumble-cli/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
└── contracts/
    ├── cli-command-surface.md
    └── json-output-contract.md
```

### Source Code (planned repository layout)

```text
cmd/
└── pumble-cli/
    └── main.go

internal/
├── cli/
│   ├── root.go
│   ├── config_cmd.go
│   ├── alias_cmd.go
│   ├── user_cmd.go
│   ├── conversation_cmd.go
│   ├── message_cmd.go
│   ├── thread_cmd.go
│   ├── reaction_cmd.go
│   └── file_cmd.go
├── core/
│   ├── auth/
│   ├── alias/
│   ├── targeting/
│   ├── discovery/
│   ├── messaging/
│   ├── threads/
│   ├── reactions/
│   ├── files/
│   ├── output/
│   └── errors/
├── adapters/
│   ├── addonapi/
│   ├── sessionapi/
│   ├── filehost/
│   ├── sessionstore/
│   └── configstore/
└── platform/
    └── paths/

test/
├── integration/
└── fixtures/
```

**Structure Decision**: Use a single Go module with `internal/core` for business rules and `internal/adapters` for all I/O. This keeps resolution, output shaping, and action state machines testable without live Pumble access while still supporting a rich CLI surface.

## Design Overview

### Core architectural split

1. **CLI layer**
   - Parses commands and flags.
   - Applies shared output mode and preview-mode options.
   - Delegates to use-case services rather than making HTTP or filesystem calls directly.

2. **Core use-case layer**
   - Resolves credential source, target input, aliases, message references, and file references.
   - Enforces all pre-mutation validation rules from the spec.
   - Produces typed result envelopes for human-readable and JSON rendering.

3. **Adapter layer**
   - `addonapi`: official addon `ApiKey` HTTP calls.
   - `sessionapi`: session-backed web API calls used to obtain upload tokens, finalize uploads, create drafts, and send uploaded-message payloads.
   - `filehost`: authenticated file download/upload byte transfer.
   - `sessionstore`: desktop/browser token and cookie extraction.
   - `configstore`: local profile and alias persistence with permission checks.

### Integration surfaces

- **Addon API adapter**
  - config validation
  - user lookup/list
  - conversation/channel/DM discovery
  - DM send and group DM send
  - channel send
  - channel history and search
  - thread inspection
  - reply
  - reaction add/remove
  - message edit/delete

- **Session-backed web/file-transfer adapters**
  - local session discovery from desktop storage first, browser storage second
  - upload-token acquisition
  - file-host upload
  - upload finalization
  - target-specific final-send paths for:
    - channel message with attached file
    - channel-thread reply with attached file
    - direct message with attached file
  - authenticated file download from visible file metadata

### Shared contracts

- Every command returns a stable success/failure envelope in `--json` mode.
- Every inspectable message includes explicit message-reference fields instead of a single opaque token.
- Every confirmed in-scope messaging-mutation command accepts preview mode and reports the fully resolved target/reference before a live action; session-backed file upload keeps staged live execution with structured stage reporting instead of a required preview mode.

## Implementation Phases

### Phase 1 - Foundation

- Initialize Go module and Cobra-based command skeleton.
- Implement config store, credential-source selection, permission validation, and shared result envelopes.
- Define shared domain types for targets, conversations, messages, threads, reactions, files, and errors.

### Phase 2 - Discovery and core send flows

- Implement user lookup/list and conversation lookup/list.
- Implement one-to-one DM send, multi-user DM send, and channel message send.
- Implement preview and JSON output for all send flows.

### Phase 3 - Channel inspection and follow-up workflows

- Implement channel history/search and thread inspection.
- Implement reply, reaction add/remove, and message edit/delete.
- Ensure all follow-up actions consume explicit message references and fail safely on ambiguity or access issues.

### Phase 4 - File transfer

- Implement session discovery with desktop-first and browser-fallback ordering.
- Implement file download from inspected message file metadata.
- Implement file upload for channel messages, channel-thread replies, and direct messages with staged error reporting.
- Implement separate target-specific final-send adapters and request builders for:
  - channel message upload
  - channel-thread reply upload
  - direct message upload
- Add target-specific contract tests so upload behavior is validated independently for each supported target kind.

### Phase 5 - Alias management and hardening

- Implement alias CRUD, shorthand resolution, and collision/ambiguity behavior.
- Reconcile manual live-validation notes and polish help text, examples, and diagnostics.

## Validation Strategy

- Unit tests for alias normalization, canonical-ID precedence, credential-source selection, message/file reference validation, and preview-mode behavior.
- Adapter contract tests using `httptest` for addon API and session-backed web/file-transfer clients.
- Filesystem tests for permission enforcement and local file validation.
- Fixture-based tests for session-store parsing from desktop/browser sources.
- Manual live-validation runs that require a real API key and a compatible local Pumble session, documented separately from the automated in-tree test suite.

## Risks and Mitigations

- **Two auth surfaces with different capabilities**  
  Mitigation: isolate addon API and session-backed transfer as separate adapters with explicit capability boundaries.

- **Session-store parsing is environment-sensitive**  
  Mitigation: centralize path discovery, use fixture-backed parser tests, and report which session source was selected.

- **Broad command surface could drift into duplicated logic**  
  Mitigation: force all targeting, reference parsing, preview rendering, and JSON envelopes through shared core packages.

- **File upload flow has multiple remote stages**  
  Mitigation: model upload as a stateful use case with stage-specific errors and no false success reporting.

## Complexity Tracking

No constitution violations require justification in this plan.
