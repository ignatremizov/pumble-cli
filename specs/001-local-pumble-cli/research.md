# Research: Local Pumble API CLI

## Decision 1: Use a single Go module with explicit adapter boundaries

- **Decision**: Implement the product as one Go CLI module with pure core packages and thin adapters for addon API, session-backed web APIs, file-host transfer, session discovery, and config persistence.
- **Why**:
  - The constitution requires testable adapters and pure core logic.
  - The feature spans many commands but reuses the same resolution, output, and validation rules.
  - Go fits the requested production stack and single-binary distribution goal.
- **Alternatives considered**:
  - Keep building in Python from the current prototypes. Rejected because the user explicitly set Go as the production implementation language and the current Python files are validation tooling only.
  - Use a plugin or multi-process architecture. Rejected as unnecessary complexity for a local-first CLI.

## Decision 2: Use Cobra for the CLI contract, not ad hoc `flag` wiring

- **Decision**: Use `github.com/spf13/cobra` for subcommands, shared flags, examples, and help generation.
- **Why**:
  - The command surface is large enough that nested commands and shared persistent flags matter.
  - Cobra keeps parser behavior and help output consistent across discovery, messaging, and file commands.
  - It reduces custom boilerplate while preserving predictable execution.
- **Alternatives considered**:
  - Standard library `flag` only. Rejected because the number of subcommands and shared options would produce repetitive parser code and weaker help ergonomics.
  - Heavier config/CLI frameworks. Rejected to keep dependencies focused.

## Decision 3: Keep configuration and alias persistence in separate local JSON files

- **Decision**: Store local profile/config in one secret-bearing JSON file and aliases in a separate JSON file under the XDG config directory.
- **Why**:
  - The spec requires config and alias data to remain locally owned and distinct from remote Pumble data.
  - Separate files make credential permission checks and alias CRUD simpler and safer.
  - JSON is easy to inspect, test, and migrate for a small local CLI.
- **Planned layout**:
  - `${XDG_CONFIG_HOME:-~/.config}/pumble-cli/profile.json`
  - `${XDG_CONFIG_HOME:-~/.config}/pumble-cli/aliases.json`
- **Permission policy**:
  - parent directory: `0700`
  - `profile.json`: `0600`
  - `aliases.json`: `0600`
- **Alternatives considered**:
  - One merged config file. Rejected because it couples secret-bearing and non-secret data too tightly.
  - YAML/TOML. Rejected because JSON is sufficient and minimizes parser and serialization ambiguity.
  - OS keychain. Rejected because the spec explicitly says keychain integration is out of scope for v1.

## Decision 4: Treat addon API and session-backed transfer as separate capability sets

- **Decision**: Model the official addon `ApiKey` API and the validated session-backed web/file-transfer flow as two different adapters with distinct authentication material, error classes, and feature lists.
- **Why**:
  - The spec is explicit that file upload/download must not be misrepresented as addon-API-only behavior.
  - Keeping the surfaces separate prevents accidental assumptions that one credential works for both.
  - Separate adapters make it easier to render actionable auth/session errors.
- **Resulting capability split**:
  - **Addon API**: config validation, discovery, DM send, channel send, history/search, thread inspection, reply, reactions, edit/delete
  - **Session-backed flow**: implemented file download plus upload token, upload bytes, finalize upload, and message send with attachment; only the upload side is currently grounded by in-tree live captures
- **Alternatives considered**:
  - A single generic “Pumble client”. Rejected because it would blur auth rules and complicate testing.

## Decision 5: Prefer desktop-app local session storage, then fall back to browser storage

- **Decision**: Resolve session-backed file-transfer auth from desktop-app local storage first, then fall back to compatible browser storage if desktop data is unavailable or unusable.
- **Why**:
  - The user explicitly set desktop-app local session storage as the primary session source.
  - Existing validation scripts already proved desktop storage contains the required live session material.
  - Browser storage is useful as fallback but should not become the default path.
- **Implementation notes**:
  - Desktop sources may include Electron LevelDB entries and Chromium/Electron cookies.
  - Browser fallback may require SQLite-backed cookie/local-storage reads and Snappy decoding for certain payloads.
  - The CLI should report which session source was active when that matters for diagnosis.
- **Alternatives considered**:
  - Browser-only support. Rejected because it conflicts with the planning assumption.
  - Prompting users for raw tokens/cookies. Rejected as worse ergonomics and weaker security.

## Decision 6: Use pure-Go readers for session stores and avoid CGO

- **Decision**: Use pure-Go dependencies for LevelDB, SQLite, and Snappy handling so the shipped CLI remains a straightforward Go binary without CGO coupling.
- **Why**:
  - Single-binary distribution is a core reason Go was chosen.
  - Session-store discovery should not introduce platform-specific native build requirements if avoidable.
- **Chosen libraries**:
  - `github.com/syndtr/goleveldb/leveldb`
  - `modernc.org/sqlite`
  - `github.com/golang/snappy`
- **Alternatives considered**:
  - `mattn/go-sqlite3`. Rejected because CGO would complicate builds and distribution.

## Decision 7: Standardize all `--json` output around a shared envelope

- **Decision**: All JSON-mode commands return a common top-level envelope with success status, command metadata, execution mode, credential/session-source diagnostics when relevant, and either typed `data` or typed `error`.
- **Why**:
  - The constitution requires a human-centric CLI with stable structured output.
  - The spec requires JSON output for both successful and unsuccessful outcomes.
  - A shared envelope makes scripting and testing easier across many commands.
- **Envelope shape**:
  - `ok`
  - `command`
  - `mode`
  - `credentialSource`
  - `sessionSource`
  - `data`
  - `error`
- **Alternatives considered**:
  - Per-command ad hoc JSON. Rejected because it becomes brittle and inconsistent.

## Decision 8: Model preview and live mutation through the same use-case pipeline

- **Decision**: Preview mode must run the same resolution and validation path as live mutation, then stop before the adapter mutation call.
- **Why**:
  - The spec requires safe preview/dry-run for all mutating messaging actions.
  - Divergent preview code would risk preview/live mismatches.
- **Alternatives considered**:
  - Simple text-only previews that do not perform full resolution. Rejected because they would not satisfy the safety requirements.

## Decision 9: Make message and file references first-class typed objects

- **Decision**: Represent actionable message references and file references as structured domain objects shared across history, search, thread inspection, follow-up mutations, download flows, and JSON output.
- **Why**:
  - The spec forbids reliance on a single opaque message token when explicit fields are available.
  - Thread and follow-up workflows depend on retaining channel context, message ID, and visibility-scoped metadata.
- **Key fields**:
  - `messageId`
  - `conversationKind`
  - `channelId`
  - `channelName`
  - `threadRootMessageId` when relevant
  - file metadata and locator fields when present

## Decision 10: Use staged state machines for file upload and download

- **Decision**: Model file transfer as explicit multi-stage workflows rather than one large opaque adapter call, and treat file upload final-send behavior as target-specific for channel messages, channel-thread replies, and direct messages.
- **Why**:
  - The upload flow has distinct failure points: local file validation, session resolution, token acquisition, byte upload, finalize, and message send.
  - The final send step is not one generic action: channel messages, thread replies, and direct messages have different target-resolution inputs and are likely to require different payload builders or adapter calls.
  - The download flow has distinct preconditions: visible file selection, session availability, destination validation, and retrieval.
  - Stage-specific reporting is required by the spec.
- **Upload stages**:
  - validate local file
  - resolve session source
  - resolve upload target kind and canonical target context
  - acquire upload token
  - upload bytes to file host
  - finalize uploaded file
  - send uploaded file through one of three final-send paths:
    - channel message with attachment
    - channel-thread reply with attachment
    - direct message with attachment
- **Download stages**:
  - resolve file reference from inspected message output
  - validate session source
  - validate destination
  - retrieve bytes
  - persist file locally

## Decision 11: Constrain v1 platform support to Linux while keeping path discovery extensible

- **Decision**: Plan and test v1 against Linux desktop paths first because the validated prototype tooling and known local session-store locations are Linux-specific.
- **Why**:
  - This avoids pretending that session discovery is already cross-platform when it has only been validated on Linux.
  - It is a planning decision, not a long-term architectural limitation.
- **Alternatives considered**:
  - Claim immediate cross-platform support. Rejected because it is not grounded by the validated local session-source paths.
- **Impact**:
  - Not a planning blocker.
  - This Linux-first scope is intentional for the current validated user environment, not an accidental narrowing.
  - Future OS support should be additive in `internal/platform/paths` and `internal/adapters/sessionstore`.

## Decision 12: Keep live integration testing opt-in and isolated from unit/contract tests

- **Decision**: Use unit tests, adapter contract tests, and fixture-based parser tests by default, with separately gated live integration tests for real Pumble access.
- **Why**:
  - The repo currently contains no production code and must remain easy to test locally and in CI without secrets.
  - Live Pumble tests depend on mutable remote state and local session presence.
- **Alternatives considered**:
  - Depend mainly on live integration testing. Rejected because it would slow feedback and make the codebase fragile.

## Planning outcome

- No unresolved item is currently planning-blocking.
- The remaining unknowns are implementation details inside the session-backed adapters and destination-specific file-upload payloads; the plan already isolates those behind adapter contracts so implementation can proceed without reopening scope.
