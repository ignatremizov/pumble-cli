# Foundation Notes

This document records implementation-facing notes established by the dependency-critical setup and foundation slice.

## Implemented package boundaries

- `internal/cli/` owns Cobra wiring, shared persistent flags, and exit-code propagation.
- `internal/core/auth/` owns the saved-profile model, credential selection, and config-command use cases.
- `internal/core/alias/` owns alias normalization, shorthand derivation, ambiguity detection, and alias CRUD use cases.
- `internal/core/targeting/` owns canonical parsing and shared resolution result shapes.
- `internal/core/output/` owns the shared JSON envelope and human-rendering interfaces.
- `internal/core/errors/` owns the stable machine-readable error code and stage taxonomy.
- `internal/adapters/configstore/` owns local JSON persistence and permission enforcement.
- `internal/adapters/addonapi/` owns the implemented addon `ApiKey` request/response adapters for discovery, messaging, thread inspection, reactions, and message mutation flows.
- `internal/platform/paths/` owns XDG config resolution and Linux-first session path discovery.

## Credential and session boundaries

- Addon API credentials are selected from `PUMBLE_API_KEY` first, then the saved local profile.
- If `--api-key` is explicitly wired by a command path, it is treated as the invocation-scoped override and therefore wins over `PUMBLE_API_KEY`.
- An explicitly empty `--api-key` still suppresses `PUMBLE_API_KEY` fallback and fails as a local credential error.
- Saved credentials are only considered usable when the config directory is `0700` and the secret-bearing profile file is `0600`.
- Saved credentials are only considered usable when both paths are also owned by the current local user.
- Saved profile and alias trust checks reject symlinked directories/files anywhere along the trusted path chain, so local trust applies only to direct private paths.
- Existing secret-bearing profile files must already be `0600` before rewrite; the foundation layer rejects rewriting a relaxed-mode `profile.json`.
- Persisted saved API keys are trimmed during profile normalization and before active credential selection so padded saved keys do not leak into addon requests.
- `config init` supports either interactive one-line API-key input or `--saved-api-key` for non-interactive setup.
- Interactive input is only used when `--saved-api-key` is omitted entirely; an explicitly empty `--saved-api-key` fails locally.
- Session-backed file transfer remains a distinct surface. The foundation layer only establishes Linux-first path helpers and fixture curation structure; it does not blur those flows into the addon API client.
- Linux-first browser-session helpers now provide ordered candidate paths for both distro Firefox and Snap Firefox profiles, plus best-effort Google Chrome and Chromium cookie-store probing when readable local cookie values are available.

## Shared targeting notes

- Explicit message-reference parsing populates the typed `MessageReference` field in shared resolution output; it does not collapse `messageId` into a display label.
- Canonical target parsing only bypasses alias resolution for syntactically valid canonical IDs, not for arbitrary strings that merely start with `u_` or `c_`.
- Alias-backed target resolution helpers preserve that canonical-ID precedence for later lookup and messaging slices.
- Alias update preflights duplicate rename conflicts as direct `alias_invalid` config-stage failures instead of leaking save-time shorthand-collision errors.
- Alias update preserves `UpdatedAt` for true no-op updates where no persisted alias fields changed.
- Alias update rejects conflicting selector pairs as direct `alias_invalid` config-stage failures instead of silently preferring one.

## Shared output and error contract

- `--json` responses use one top-level envelope with `ok`, `command`, `mode`, `credentialSource`, `sessionSource`, `data`, and `error`.
- Unauthenticated placeholder or local-only responses keep `credentialSource` present as explicit `null` to preserve the documented schema.
- The CLI intentionally exposes `help` as a supported helper command; JSON help uses `help` for root help and `help <command path>` for targeted help command identifiers.
- JSON help for implemented commands is not placeholder data; it returns a concrete help payload with topic, usage, and visible subcommands while preserving the shared envelope.
- The help payload must use stable command grammar in `usage`; moving `--json` between the root command and the help target must not change the reported usage string.
- The reserved command tree now registers the documented concrete leaf command identifiers so placeholder JSON responses can report stable command IDs like `config validate` or `message send-dm`.
- The implemented command surface now emits live JSON/human output for config, alias, discovery, messaging, thread, reaction, and file-transfer workflows; placeholder output is only for the root command and namespace probes.
- Central CLI failures that happen before command execution, including Cobra flag parsing errors, also emit the shared failure envelope in JSON mode.
- Those central CLI/parser failures are classified as local config/CLI failures for scripts, not as remote upstream failures.
- When a concrete command path can be inferred before the parser fails, JSON failure envelopes preserve the same stable command identifier used by success envelopes instead of collapsing to the root.
- Unexpected trailing tokens under reserved namespaces are treated as those same local CLI/config failures rather than placeholder success.
- The stable error payload shape is `{code,message,stage,details}`.
- Exit codes use distinct buckets for config/CLI, auth, resolution/preview, remote/download/upload, and local filesystem failures.
- `config validate` uses `mode: "validate"` in both success and failure JSON envelopes.
- The CLI wires `config validate` through the addon request validator, so saved base-URL issues fail during request construction rather than silently passing a non-empty-key check.
- That validation rule still applies when auth selection prefers `PUMBLE_API_KEY` or `--api-key`; env override does not hide invalid saved-profile base-URL metadata when saved profile metadata is still being consulted.
- If saved profile metadata exists but fails trust validation or cannot be read, addon-backed commands fail fast instead of silently dropping back to the default addon API base URL.
- Successful `config show` also lifts the known active credential source into the top-level JSON `credentialSource` field, while empty-state `config show` and local-only alias operations keep it explicit `null`.
- `config show` tolerates an absent local profile/config directory and still returns the visible config/profile paths plus default config state.
- When `--api-key` is explicitly provided but unusable after trimming, `config show` does not fall back to reporting `saved` as the active credential source for that invocation.
- Shared addon-client construction for discovery/history commands keeps trusted saved `apiBaseURL` metadata attached even when auth selection prefers `PUMBLE_API_KEY` or `--api-key`.

## Tooling guardrails

- The repository now includes a checked-in `golangci-lint` v2 config at `.golangci.yml`.
- Foundation changes are expected to pass both `golangci-lint run` and `go test ./...`.

## Saved profile write contract

- Persisted profile writes require a non-empty `savedApiKey`; the foundation layer does not accept writing an empty saved credential and deferring failure to later credential selection.

## Alias catalog persistence contract

- Alias catalogs are normalized and collision-checked on both save and load so persisted entries keep `NormalizedAlias` and `ShorthandKeys` usable across round trips.
- Alias CRUD outputs preserve the explicit saved alias entry instead of collapsing follow-up state into opaque summaries.
- Alias persistence only advances `UpdatedAt` for entries that were actually rebuilt or added; untouched entries keep their previous metadata timestamps.

## Config path resolution

- `XDG_CONFIG_HOME` is only honored when it is absolute; relative values are ignored and the CLI falls back to `${HOME}/.config/pumble-cli`.
- `--config-dir` overrides are normalized to absolute paths before trust validation.

## Early live-fixture curation

- `test/fixtures/addonapi/` is the in-tree home for addon-API endpoint payloads, whether they are redacted live captures or synthetic contract fixtures.
- `test/fixtures/sessionapi/` is reserved for staged session-backed transfer payloads and redacted capture references.
- `test/fixtures/addonapi/` remains the authoritative in-tree source for the addon payload shapes exercised directly by tests; `test/fixtures/sessionapi/` is currently curated reference material until those transfer tests are wired to fixture-backed assertions.
- Use the existing Python scripts only as capture aids and payload-shape references.
- Redact secrets and workspace-private values while preserving request/response field structure.
