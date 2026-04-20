# CLI Command Surface Contract

## Goals

- Keep the command grammar stable across discovery, messaging, follow-up actions, and file transfer.
- Make preview and JSON behavior consistent.
- Keep message and file references explicit instead of hidden behind opaque tokens.

## Global flags

| Flag | Applies to | Contract |
|---|---|---|
| `--json` | core commands | Return the shared JSON envelope instead of human-readable output. |
| `--preview` | confirmed in-scope remote-mutating messaging commands | Run full resolution and validation, then stop before remote mutation. |
| `--help`, `-h` | all commands | Route through the same supported help surface as `pumble help ...`; in `--json` mode this must still return the shared help envelope instead of plain text. |
| `--config-dir` | all commands | Override the default XDG config directory for testing or advanced usage. |
| `--api-key` | commands that construct addon-authenticated clients, including `config show` and `config validate` | Explicit invocation-scoped credential input; when present it overrides `PUMBLE_API_KEY`, and when omitted `PUMBLE_API_KEY` remains the supported environment override. |

Reserved namespace commands that have not yet landed concrete behavior still MUST return the shared JSON envelope when invoked with `--json`; they MUST NOT fall back to human help text in JSON mode.

The reserved command surface is limited to the documented grammar in this contract. `help` is an intentional supported helper command in that grammar. Unsupported helper commands, including Cobra's default shell-completion command, MUST NOT be exposed unless this contract is updated accordingly.

## Planned command tree

```text
pumble help [command...]

pumble config init
pumble config show
pumble config validate

pumble alias add
pumble alias update
pumble alias list
pumble alias remove

pumble user list
pumble user lookup

pumble conversation list
pumble conversation lookup

pumble message send-dm
pumble message send-dm-group
pumble message send-channel
pumble message history
pumble message search
pumble message reply
pumble message edit
pumble message delete

pumble thread get

pumble reaction add
pumble reaction remove

pumble file download
pumble file upload
```

## Help command contract

### `pumble help [command...]`

Returns human help text by default and the shared JSON help envelope in `--json` mode.

**Behavior**

- `pumble help --json` uses `command: "help"` in the shared JSON envelope.
- `pumble help <command path> --json` uses `command: "help <command path>"`, for example `help message send-dm`.
- `pumble <command path> --help --json` and `pumble <command path> -h --json` must return the same shared help envelope as the explicit `help` command path.
- JSON help must report stable `usage` for the same help topic regardless of whether `--json` is supplied before or after the command path.
- The `help` command is a supported command path and should appear in CLI help output.
- Built-in help text may still display inherited persistent globals that are not actually supported for the resolved command. Validation still applies when those flags are supplied.

## Command contracts

### `pumble config init`

Creates or updates the one saved local profile.

**Inputs**

- `--workspace-label <label>` optional
- `--saved-api-key <value>` optional non-interactive API key input
- interactive one-line API key input when `--saved-api-key` is omitted
- `--api-base-url <url>` optional diagnostic/test override for the saved profile

An explicitly provided empty `--saved-api-key` is a local validation error; it does not fall back to interactive input.

**Behavior**

- writes or updates `profile.json`
- rejects empty persisted API keys before writing
- enforces local permission rules before success
- rejects symlinked config directories/files before success
- uses the effective absolute config root; relative `XDG_CONFIG_HOME` values are ignored in favor of the normal fallback
- rejects rewriting an existing non-`0600` secret-bearing `profile.json`
- does not perform remote mutation

### `pumble config validate`

Validates saved or overridden credential access and reports the active credential source.

**Outputs**

- credential source
- validation result for local credential selection and real addon request construction readiness
- actionable auth/config error on failure
- env credential override does not suppress invalid saved-profile base-URL errors when saved profile metadata is still consulted

### `pumble config show`

Shows the visible saved-profile state without printing the secret value.

**Outputs**

- config directory
- profile path
- saved credential presence
- saved API base URL and workspace label
- active credential source when it can be determined
- valid empty-state output even when no local profile has been saved yet

An explicitly empty `--api-key` override does not make `config show` report `saved` as the active credential source for that invocation.

### `pumble alias add`

Adds one alias entry for a canonical user or channel target.

**Usage**

`pumble alias add --alias <value> --kind <user|channel> ((--user-id <id> | --email <email>) | (--channel-id <id> | --channel-name <name>)) [--display-name <text>]`

**Required inputs**

- `--kind user|channel`
- one canonical identifier set:
  - user: `--user-id` or `--email`
  - channel: `--channel-id` or `--channel-name`
- `--alias <value>`
- `--display-name <text>` optional visible label and shorthand source

### `pumble alias update`

Updates one existing alias entry.

**Usage**

`pumble alias update --alias <value> [--new-alias <value>] [--kind <user|channel>] [((--user-id <id> | --email <email>) | (--channel-id <id> | --channel-name <name>))] [--display-name <text>]`

**Required inputs**

- `--alias <existing value>`

**Optional inputs**

- `--new-alias <value>` rename the alias key
- `--kind user|channel` override the stored target kind
- user target fields: `--user-id` or `--email`
- channel target fields: `--channel-id` or `--channel-name`
- `--display-name <text>` update visible label and shorthand derivation

When omitted, update keeps the existing stored field value.
Conflicting selector pairs are local validation errors; the command does not silently prefer one.

### `pumble alias list`

Lists saved local aliases in normalized-alias order.

### `pumble alias remove`

Removes one saved local alias.

**Required inputs**

- `--alias <value>`

### `pumble user list`

Lists accessible users.

**Optional filters**

- `--query <text>`

### `pumble user lookup`

Looks up one visible user from the accessible user set.

**Required inputs**

- `--query <text>`

**Local validation**

- empty query values after trimming are rejected locally before auth or remote discovery work

### `pumble conversation list`

Lists accessible channels and/or DMs.

**Optional filters**

- `--kind channel|dm|dm_group|all`
- `--query <text>`

### `pumble conversation lookup`

Looks up one visible conversation from the accessible channel/DM set.

**Required inputs**

- `--query <text>`

**Optional inputs**

- `--kind channel|dm|dm_group|all`

**Local validation**

- empty query values after trimming are rejected locally before auth or remote discovery work

### `pumble message send-dm`

Sends a one-to-one direct message.

**Required inputs**

- exactly one target selector: `--email`, `--user-id`, or `--target`
- `--text <message>`

**Contract**

- `--target` resolves through canonical parsing first, then local alias lookup, then visible-user lookup
- preview must show the final resolved person and message body without sending

### `pumble message send-dm-group`

Sends a deliberate multi-user DM.

**Required inputs**

- exactly one homogeneous recipient set:
  - repeated `--email`
  - or repeated `--user-id`
- `--text <message>`

**Contract**

- mixed identifier types are rejected before mutation
- duplicate recipients are rejected before mutation
- self-recipient entries are rejected before mutation
- preview validates the final homogeneous recipient set and shows the resolved visible participant metadata when available without sending

### `pumble message send-channel`

Sends a channel message.

**Required inputs**

- exactly one channel selector: `--channel-name`, `--channel-id`, or `--target`
- `--text <message>`

**Contract**

- `--target` resolves through canonical parsing or local alias lookup before visible-channel resolution
- live send uses one canonical visible-channel selector downstream, preferring `channelId` when available
- preview shows the final resolved channel and authored message body without sending

### `pumble message history`

Returns recent messages for one selected channel.

**Required inputs**

- exactly one channel selector

**Optional inputs**

- `--limit <n>`

**Contract**

- explicit non-positive `--limit` values are rejected; they must not widen to the default history size
- channel resolution happens before `/listMessages`, and exactly one canonical resolved selector is reused downstream

### `pumble message search`

Searches messages within one selected channel.

**Required inputs**

- exactly one channel selector
- `--query <text>`

**Contract**

- empty `--query` values after trimming are rejected locally before auth or remote work
- history and search are channel-only in v1
- channel resolution happens before `/searchMessages`, and exactly one canonical resolved selector is reused downstream
- the command returns visibility-scoped inspected messages with explicit `messageId` plus channel context
- visible `files` or `attachments` metadata must remain explicit in output when exposed upstream

### `pumble thread get`

Returns the thread root and visible ordered replies.

**Required inputs**

- `--message-id <id>`
- channel context: `--channel-id` or `--channel-name`

**Contract**

- the command fetches the root and replies from one resolved visible channel only
- explicit `--limit` values must be greater than zero; zero or negative explicit values are rejected locally instead of widening reply retrieval
- output preserves the explicit root message reference plus reply `threadRootMessageId` relationships
- visible reactions and files remain explicit in root/reply output when upstream exposes them

### `pumble message reply`

Replies to a channel message.

**Required inputs**

- `--message-id <id>`
- channel context: `--channel-id` or `--channel-name`
- `--text <message>`

**Contract**

- preview validates the explicit message reference and preserves the authored body exactly as entered
- preview and live execution both confirm that the acted-on message is still visible in the selected visible channel before mutation
- live execution returns the acted-on message reference and, when upstream provides it, the created reply reference
- message body text is not locally rewritten, mention-expanded, alias-expanded, or mention-validated
- mention-like tokens are preserved as authored and do not imply notification guarantees

### `pumble reaction add`

Adds one reaction to a selected channel message.

**Required inputs**

- `--message-id <id>`
- channel context
- `--emoji <value>`

**Contract**

- preview validates the explicit message reference and emoji without mutating upstream state
- preview and live execution both confirm that the acted-on message is still visible in the selected visible channel before mutation
- live execution preserves the acted-on explicit message reference in human and JSON output

### `pumble reaction remove`

Removes one reaction from a selected channel message.

**Required inputs**

- `--message-id <id>`
- channel context
- `--emoji <value>`

**Contract**

- preview validates the explicit message reference and emoji without mutating upstream state
- preview and live execution both confirm that the acted-on message is still visible in the selected visible channel before mutation
- live execution fails with a structured remote error when the reaction cannot be removed upstream

### `pumble message edit`

Edits one message.

**Required inputs**

- `--message-id <id>`
- channel context
- `--text <replacement>`

**Contract**

- preview validates the explicit message reference and replacement body without mutating upstream state
- preview and live execution both confirm that the acted-on message is still visible in the selected visible channel before mutation
- live execution resolves channel context to one canonical visible channel selector before calling `/editMessage`

### `pumble message delete`

Deletes one message.

**Required inputs**

- `--message-id <id>`
- channel context

**Contract**

- preview validates the explicit message reference without mutating upstream state
- preview and live execution both confirm that the acted-on message is still visible in the selected visible channel before mutation
- live execution confirms only the acted-on message reference and must not imply attached files remain retrievable after deletion

### `pumble file download`

Downloads one file from inspected message metadata.

**Required inputs**

- `--message-id <id>`
- channel context
- one file selector: `--file-id`, `--file-name`, or `--file-index` (1-based)
- `--output <path>`

**Contract**

- command fails if visible message metadata does not uniquely identify one file
- command reports active session source when relevant
- command reports a structured failure when the selected local destination is invalid or becomes unsafe before final placement
- the shipped implementation is validated against real session-backed downloads during probing and implementation, but no redacted live file-download capture is committed in-tree yet

### `pumble file upload`

Uploads one local file and sends it into one supported target.

**Required inputs**

- `--file <path>`
- one target mode:
  - channel message: `--channel-id`, `--channel-name`, or `--channel-target`
  - channel-thread reply: channel context + `--message-id`
  - direct message: `--email`, `--user-id`, or `--target`

**Contract**

- `--preview` is rejected for `file upload` in v1; the command is live-only
- `--text` is optional for `file upload`; when omitted the upload sends only the attachment
- validates the local file before any remote mutation
- requires a compatible local desktop or browser session
- resolves one explicit upload target kind before any remote transfer begins
- thread-reply upload requires explicit channel context via `--channel-id` or `--channel-name`; `--channel-target` is channel-message-only in v1
- uses one of three distinct final-send paths after upload finalization:
  - channel message with attachment
  - channel-thread reply with attachment
  - direct message with attachment
- reports stage-specific failures for target resolution, session resolution, token acquisition, byte upload, upload finalization, or the target-specific final send step
- JSON failures include `details.uploadStage` for staged upload-service failures after local file validation hands off to the upload service; the documented stage set includes `resolve_session`
- channel-message upload is grounded against validated web-session traces; thread-reply and direct-message final-send payloads remain isolated inferred request shapes

## Exit-code contract

| Exit code | Meaning |
|---:|---|
| `0` | Success, including successful preview-only execution and successful help output in text or JSON mode |
| `2` | Local validation or configuration failure |
| `3` | Authentication or session-source failure, including missing compatible local session state for file transfer |
| `4` | Resolution failure, preview-only rejection, ambiguity, not found, or inaccessible target/reference |
| `5` | Remote API failure or remote file-transfer stage failure |
| `6` | Local filesystem failure |

## Human-readable output contract

- Preview output must say that no remote mutation was performed.
- Mutation success output must identify the acted-on canonical target or message reference. `file upload` human output is the narrow exception: it confirms the uploaded filename, target kind, created message ID, and finalized file metadata. JSON success for `file upload` carries the narrow `UploadResult` payload (`targetKind`, `localFile`, `file`, `message`) rather than a full target reference object.
- Inspection output must show explicit message-reference fields and visible file/reaction summaries when available.
- Diagnostic output may name the active credential source or session source, but never the secret/token value itself.
