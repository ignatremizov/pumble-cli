# Implementation Notes

## Setup and foundation slice

The initialized Go project now provides:

- a single-module Go CLI rooted at `cmd/pumble-cli`
- Cobra-based command namespaces with shared global flags
- a first-class `help` command that remains JSON-safe
- reserved concrete leaf commands that match the documented CLI grammar, even while those leaves still return placeholder behavior
- package boundaries that align with the implementation plan
- local config persistence with permission enforcement
- credential-source selection that prefers invocation override, then `PUMBLE_API_KEY`, then the saved profile
- alias normalization and shorthand ambiguity detection
- implemented config and alias command handlers for the reusable local-profile slice
- shared error and JSON envelope contracts
- addon API HTTP scaffolding without prematurely implementing higher-level user-story calls

## Worker handoff guidance

- Addon API work should build on `internal/adapters/addonapi.Client` and keep file-transfer logic out of that package.
- Session-backed transfer work should use `internal/platform/paths` for Linux-first discovery and keep desktop-first ordering explicit.
- New commands should reuse `internal/core/output` and `internal/core/errors` instead of inventing per-command output wrappers.
- Reserved namespace commands should keep returning the shared JSON envelope in `--json` mode even before their concrete subcommands land.
- The supported `help` command should keep using `help` or `help <command path>` as the JSON `command` identifier instead of collapsing to the target command identifier.
- Unsupported trailing tokens under reserved namespaces should fail as local CLI/config errors rather than being accepted as placeholder success.
- JSON-mode callers should also receive the shared failure envelope for central CLI/parser failures rather than plain-text stderr.
- The setup-time profile validator now rejects non-absolute or non-HTTP(S) addon API base URLs so invalid values fail before adapter construction.
- `config init` accepts `--saved-api-key` for non-interactive setup and otherwise reads one line of API-key input from the local terminal stream.
- `config show` and `config validate` report credential-source diagnostics without printing the secret value.
- `config validate` currently validates local active-credential selection and addon request construction readiness rather than performing a remote permission probe.
- Canonical parsing belongs in `internal/core/targeting`; alias and shorthand logic belongs in `internal/core/alias`.
- `T065` remains pending until real redacted live fixture captures are committed under `test/fixtures/addonapi/` and `test/fixtures/sessionapi/`.
