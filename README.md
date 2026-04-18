# pumble-cli

`pumble-cli` is a local-first Go CLI for Pumble messaging workflows.

The codebase is intentionally split between:

- `internal/core/` for pure use-case and domain logic
- `internal/adapters/` for upstream HTTP, local config, and future session-store I/O
- `internal/platform/paths/` for Linux-first path discovery
- `internal/cli/` for Cobra command wiring and shared execution behavior

## Current implementation status

The repository currently includes the dependency-critical setup and foundation layer:

- Go module and Cobra entrypoint
- shared root command flags for `--json`, `--preview`, `--config-dir`, and `--api-key`
- XDG-aware config paths and Linux-first session path helpers
- ordered Linux browser fallback candidates for Chrome/Chromium and distro/Snap Firefox installs
- local profile, alias, credential, targeting, output, and error foundations
- addon API client scaffolding for later feature slices
- foundational unit tests and fixture curation structure

Message sending, lookup flows, and file-transfer behavior beyond these shared foundations are still intentionally left to later task slices.

## Local-first scope

- One saved local profile only
- Linux-first support for session path discovery in v1
- Addon `ApiKey` and session-backed file-transfer flows are separate integration surfaces
- Session-backed file transfer is not implied by the addon API key alone
- `PUMBLE_API_KEY` is the documented invocation-scoped environment override; `--api-key` is a diagnostic/testing override that takes precedence when explicitly supplied
- persisted saved-profile writes require a non-empty API key and reject symlinked config directories/files
- trusted config storage rejects symlinked ancestors too, not just the final directory/file entry
- `SaveProfile` refuses to rewrite an existing relaxed-mode `profile.json`; secret-bearing writes do not pass through a permissive file-mode state
- persisted saved API keys are trimmed before active credential selection
- relative `XDG_CONFIG_HOME` values are ignored in favor of the normal home-directory fallback
- relative `--config-dir` overrides are normalized to absolute paths before trust validation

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
pumble thread get
```

Unsupported trailing tokens and typos under those reserved namespaces fail as local CLI/config errors rather than returning placeholder success.

When the current reserved command surface is probed with `--json`, the CLI now returns the shared JSON envelope with placeholder data instead of human help text so automation always receives valid JSON.
The `help` helper is an intentional supported command in that surface; JSON help uses `command` identifiers of `help` for root help and `help <command path>` for targeted help such as `help message send-dm`.

Central CLI failures encountered in JSON mode, including parser/flag errors, also return the shared failure envelope instead of plain-text stderr output.
Those parser/flag failures are classified as local CLI/config errors in the JSON envelope, not as remote upstream failures.
JSON failure envelopes also preserve the requested stable command identifier, such as `message send-dm`, when that path can be determined before parse failure.

Exit codes follow distinct buckets so scripts can distinguish configuration/CLI failures, auth failures, resolution/preview failures, remote transfer/request failures, and local filesystem failures.

## Fixture readiness note

The fixture directories under `test/fixtures/addonapi/` and `test/fixtures/sessionapi/` are still scaffold-only in this stream. Real redacted live captures for `T065` have not been committed yet, so later adapter contract slices must treat fixture curation as pending.

See `specs/001-local-pumble-cli/contracts/cli-command-surface.md` for the authoritative planned subcommand contract and `specs/001-local-pumble-cli/contracts/json-output-contract.md` for the shared JSON envelope contract.
