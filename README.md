# pumble-cli

`pumble-cli` is a local-first Go CLI for Pumble messaging workflows.

Made with <3 with OpenAI ChatGPT `gpt-5.4`.

## Project docs

- [LICENSE](LICENSE)
- [CHANGELOG.md](CHANGELOG.md)
- [CONTRIBUTING.md](CONTRIBUTING.md)
- [SECURITY.md](SECURITY.md)
- [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)
- [AI_POLICY.md](AI_POLICY.md)
- [AI_DCO_ADDENDUM.md](AI_DCO_ADDENDUM.md)
- [DEVELOPER_CERTIFICATE_OF_ORIGIN](DEVELOPER_CERTIFICATE_OF_ORIGIN)

The codebase is intentionally split between:

- `internal/core/` for pure use-case and domain logic
- `internal/adapters/` for upstream HTTP, local config, and session-store/file-transfer I/O
- `internal/platform/paths/` for Linux-first path discovery
- `internal/cli/` for Cobra command wiring and shared execution behavior

## Implemented config and alias commands

The current repository implements the reusable local configuration and alias-management slice:

```text
pumble config init
pumble config show
pumble config validate
pumble alias add
pumble alias update
pumble alias list
pumble alias remove
```

Highlights:

- `pumble config init` persists one saved profile in CLI-owned local storage.
- `pumble config show` reports visible saved-profile state without printing the secret.
- `pumble config show` returns a valid empty-state result, including config/profile paths, even before anything has been saved.
- `pumble --api-key '' config show` does not falsely report `saved` as the active credential source for that invocation.
- `pumble config validate` reports the active credential source as `saved` or `env` and validates local addon-request readiness without exposing the API key value.
- `pumble config validate` exercises real addon request construction using the selected base URL and credential source; malformed saved base URLs fail there even when the key is non-empty.
- an env or `--api-key` credential override does not mask invalid saved-profile base-URL metadata when validation still consults that saved profile for request-construction readiness
- addon-backed commands also fail fast when saved-profile metadata exists but is unreadable or untrusted; env or `--api-key` override does not silently fall back to the default addon base URL in that case
- env or `--api-key` credential override also preserves a trusted saved non-default `apiBaseURL` for addon-backed commands outside the config command surface
- `pumble alias` CRUD persists local aliases separately from remote Pumble data.
- Alias-backed target resolution keeps canonical IDs authoritative; alias lookup only runs when the input is not already a valid canonical identifier.
- alias rename conflicts fail as direct local alias-validation errors instead of surfacing save-time ambiguity noise

## Implemented messaging commands

The first mutation slice is now live for direct messages and channel sends:

```text
pumble message send-dm
pumble message send-dm-group
pumble message send-channel
pumble message history
pumble message search
pumble message reply
pumble thread get
pumble reaction add
pumble reaction remove
pumble message edit
pumble message delete
pumble file download
pumble file upload
```

Highlights:

- `message send-dm` supports exactly one selector from `--email`, `--user-id`, or `--target`.
- `message send-dm --target` resolves canonical inputs first, then local aliases, then visible-user lookup.
- `message send-dm-group` accepts one homogeneous repeated recipient set via `--email` or `--user-id`, rejects mixed identifier kinds, and rejects duplicate recipients before mutation.
- `message send-channel` supports exactly one selector from `--channel-name`, `--channel-id`, or `--target`.
- `message send-channel --target` resolves canonical/alias-backed inputs and then sends through one canonical visible channel selector, preferring `channelId` when available.
- explicit `message send-channel --channel-id/--channel-name` and `file upload --channel-id/--channel-name` resolve through exact `/getChannel` lookup instead of depending on `/listUsers` enrichment.
- `--preview` now runs the real resolution and validation path for these send commands and returns preview envelopes instead of placeholder output.
- Live `message send-channel` responses include an explicit sent-message reference when upstream returns a message ID.
- `message reply` requires one explicit channel message reference via `--message-id` plus channel context and returns the acted-on message plus the created reply reference when upstream returns a reply ID.
- `thread get` resolves one visible channel, fetches the root via `/fetchMessage`, fetches replies via `/fetchThreadReplies`, and preserves explicit root/reply relationships in both human and JSON output.
- `reaction add` and `reaction remove` require one explicit channel message reference plus `--emoji` and preserve that explicit reference in preview and JSON output.
- `message edit` resolves one visible channel to a canonical selector before sending the documented `/editMessage` request.
- `message delete` uses the same explicit message-reference contract and does not claim anything about attached-file retention after deletion.
- `file download` resolves one explicit visible file from inspected message metadata, uses desktop-session cookies first, and otherwise selects the strongest compatible browser-backed session source from the readable Firefox and Chromium-family profiles on disk. The active `sessionSource` is reported in JSON output.
- `file upload` is a staged live-only workflow in v1. It validates the local file first, resolves the final target, resolves a compatible local session, uploads bytes, finalizes the file, and then sends through one of three final-send paths: channel message, thread reply, or direct message.
- Channel-message upload is grounded against validated web-session traces; thread-reply and direct-message upload final-send shapes are isolated behind dedicated adapters and remain explicitly inferred pending broader live capture.
- Message bodies are passed through exactly as authored in this slice; no local body rewriting, alias expansion, mention canonicalization, local mention validation, or notification guarantees occur.

## Current implementation status

The repository currently includes the dependency-critical setup and foundation layer:

- Go module and Cobra entrypoint
- shared root command flags for `--json`, `--preview`, `--config-dir`, and `--api-key`
- XDG-aware config paths and Linux-first session path helpers
- ordered Linux browser session candidates for distro/Snap Firefox and best-effort Chrome/Chromium profile probing
- local profile, alias, credential, targeting, output, and error foundations
- addon API client scaffolding plus live DM/channel-send, visible-user/conversation discovery, and channel history/search foundations
- foundational unit tests and fixture curation structure

The implemented addon-backed workflow slices now support:

- one-to-one direct-message send
- deliberate multi-user DM send
- channel send with canonical or alias-backed target resolution
- thread inspection with explicit root/reply relationships
- channel reply with explicit message references
- reaction add and reaction remove with explicit message references
- single-message edit and single-message delete with explicit message references
- visible user list and lookup
- visible conversation list and lookup across channels, DMs, and DM groups
- channel-scoped message history and channel-scoped message search
- explicit inspected message references that preserve visible reaction and file metadata
- session-backed file download with explicit file selectors
- session-backed file upload for channel messages, thread replies, and direct messages

## Local-first scope

- One saved local profile only
- Linux-first support for session path discovery in v1
- Addon `ApiKey` and session-backed file-transfer flows are separate integration surfaces
- Session-backed file transfer is not implied by the addon API key alone
- desktop-app local session storage is the primary file-transfer session source; browser storage is fallback only
- `PUMBLE_API_KEY` is the documented invocation-scoped environment override; `--api-key` is a diagnostic/testing override that takes precedence when explicitly supplied
- an explicitly provided empty `--api-key` suppresses `PUMBLE_API_KEY` fallback and fails as a local credential error
- persisted saved-profile writes require a non-empty API key and reject symlinked config directories/files
- trusted config storage rejects symlinked ancestors too, not just the final directory/file entry
- `SaveProfile` refuses to rewrite an existing relaxed-mode `profile.json`; secret-bearing writes do not pass through a permissive file-mode state
- persisted saved API keys are trimmed before active credential selection
- relative `XDG_CONFIG_HOME` values are ignored in favor of the normal home-directory fallback
- relative `--config-dir` overrides are normalized to absolute paths before trust validation
- `config init` accepts `--saved-api-key` for non-interactive setup and otherwise reads one line of API-key input locally
- `config init --saved-api-key ''` is treated as an explicit local validation error, not as a prompt fallback
- `config validate` is a local validation flow for selected credentials and addon request configuration; it does not mutate upstream state
- no-op alias updates preserve existing metadata timestamps instead of manufacturing a fresh update time

## Developer workflows

Build the CLI:

```bash
make build
```

Run the full test suite:

```bash
make test
```

Run the repository lint suite:

```bash
make lint
```

Format touched Go packages:

```bash
gofmt -w ./cmd ./internal ./test
```

Or use the lightweight Go formatter target:

```bash
make fmt
```

The repository also includes a checked-in `golangci-lint` v2 config in `.golangci.yml`. The current foundation slice is expected to pass:

```bash
golangci-lint run
```

## Planned command surface

The initialized root command already reserves the shared global flags used across the planned command tree:

```text
pumble --json --preview --config-dir <dir> --api-key <key>
```

Grouped command namespaces are present to keep the help surface stable while feature slices land incrementally:

```text
pumble help [command...]
pumble config
pumble alias
pumble user
pumble conversation
pumble message
pumble thread
pumble reaction
pumble file
```

The reserved tree now also registers the documented concrete leaf command identifiers, such as:

```text
pumble config validate
pumble message send-dm
pumble message reply
pumble reaction add
pumble thread get
pumble file download
pumble file upload
```

Unsupported trailing tokens and typos under those reserved namespaces fail as local CLI/config errors rather than returning placeholder success.

The documented command leaves above are now implemented in the current tree. JSON help for namespaces still returns the shared envelope with available subcommands so automation can introspect the CLI surface without scraping human help text.
JSON help for implemented commands now returns a concrete help payload in the shared envelope rather than placeholder data.

When the current reserved command surface is probed with `--json`, the CLI now returns the shared JSON envelope with placeholder data instead of human help text so automation always receives valid JSON.
The `help` helper is an intentional supported command in that surface; JSON help uses `command` identifiers of `help` for root help and `help <command path>` for targeted help such as `help message send-dm`.

Central CLI failures encountered in JSON mode, including parser/flag errors, also return the shared failure envelope instead of plain-text stderr output.
Those parser/flag failures are classified as local CLI/config errors in the JSON envelope, not as remote upstream failures.
JSON failure envelopes also preserve the requested stable command identifier, such as `message send-dm`, when that path can be determined before parse failure.

Exit codes follow distinct buckets so scripts can distinguish configuration/CLI failures, auth failures, resolution/preview failures, remote transfer/request failures, and local filesystem failures.

## Discovery semantics

- `user list` and `conversation list` are non-mutating visibility-scoped discovery commands.
- `user lookup` and `conversation lookup` return one resolved match when the visible result set narrows to exactly one item; otherwise they return safe ambiguous or not-found results.
- explicitly empty `user lookup --query` and `conversation lookup --query` inputs fail locally before auth or remote discovery work
- invalid conversation-kind filters fail locally instead of widening behavior to every conversation
- `message history` and `message search` are channel-only in v1. They do not imply DM history, DM search, or workspace-wide search.
- `message history` / `message search` validate local channel selector shape before credential loading so malformed invocations fail as local selector/config errors
- `message search --query` must be non-empty after trimming and fails locally before auth loading when empty
- `message history --limit` must be greater than zero; explicit `0` or negative values are rejected instead of widening to the default page size
- channel history/search resolve the channel first and then reuse exactly one canonical selector for downstream addon requests, preferring the resolved `channelId` when available
- after resolution, history/search still enforce the channel-only boundary and reject DM or DM-group resolutions before any downstream message call
- author display enrichment for history/search is best-effort; message inspection still succeeds with raw author IDs when visible user-directory enrichment is unavailable
- DM and DM-group discovery results preserve conversation IDs plus participant metadata, but do not populate channel-only `channelId` / `channelName` fields
- inspected message output preserves explicit `messageId` plus channel context, visible reactions, and visible file metadata in both human and JSON output so later reply/reaction/edit/delete/download flows do not need one opaque local token.
- `thread get` preserves the explicit root message reference plus reply `threadRootMessageId` links so follow-up commands can target the same thread without reconstructing context.
- reply and reaction follow-up commands require explicit channel message references rather than inferred local handles; preview mode shows those references without mutating upstream state.
- when visible file or attachment entries lack a stable unique locator and duplicate-looking references remain after shaping, inspected output marks them with `locatorState=ambiguous` instead of pretending they are uniquely actionable.

## Verification status

- `go test ./...` passes on the current tree.
- `golangci-lint run` passes on the current tree.
- Addon fixture curation now includes redacted live captures for validated discovery/message payloads.
- Session-backed fixture curation now includes redacted live captures for the validated channel-upload flow, stored as curated references rather than replayed test inputs.
- Remaining live-validation gaps: channel-message upload is grounded end-to-end, but the thread-reply and direct-message final-send request shapes are still inferred from the web app flow and isolated behind dedicated adapters, and there is still no redacted live file-download transfer capture committed in-tree.

## Fixture readiness note

The fixture directories under `test/fixtures/addonapi/` and `test/fixtures/sessionapi/` now include redacted live captures for the validated addon and session-backed channel-upload flows as curated reference material. Synthetic fixtures and `httptest` responses still drive the current automated contract suites, and the thread-reply/direct-message upload final-send shapes still need broader live capture.

See `specs/001-local-pumble-cli/contracts/cli-command-surface.md` for the authoritative planned subcommand contract and `specs/001-local-pumble-cli/contracts/json-output-contract.md` for the shared JSON envelope contract.
