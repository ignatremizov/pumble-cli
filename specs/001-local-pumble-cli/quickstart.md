# Quickstart: Local Pumble API CLI

This quickstart describes the implemented verification flow for the current Go CLI.

## Prerequisites

- Linux workstation with Go 1.24 installed
- valid Pumble addon API key
- local Pumble desktop session available for preferred file-transfer auth
- optional compatible browser session available as fallback for file transfer

## 1. Build the CLI

```bash
go build -o bin/pumble ./cmd/pumble-cli
```

## 2. Initialize local config

Persist one reusable local profile:

```bash
./bin/pumble config init --workspace-label "primary" --saved-api-key "***"
```

Expected result:

- `profile.json` is written under the XDG config directory
- directory permissions are `0700`
- secret-bearing config file permissions are `0600`
- the saved API key is not printed back to the terminal or JSON output

## 3. Validate the active credential source

Saved credential path:

```bash
./bin/pumble config validate
```

Environment override path:

```bash
PUMBLE_API_KEY=*** ./bin/pumble config validate --json
```

Expected result:

- validation reports the active credential source as `saved` or `env`
- validation confirms local addon request readiness using the selected credential source
- no secret value is printed

## 4. Discover canonical targets

List users:

```bash
./bin/pumble user list --query ann
```

List conversations:

```bash
./bin/pumble conversation list --kind all --json
```

## 5. Manage aliases

Create a user alias:

```bash
./bin/pumble alias add --kind user --alias ann --email ann@example.com
```

Create a channel alias:

```bash
./bin/pumble alias add --kind channel --alias bot --channel-name bot
```

List aliases:

```bash
./bin/pumble alias list --json
```

Rename an alias:

```bash
./bin/pumble alias update --alias ann --new-alias ann-m --display-name "Ann Morrison"
```

Remove an alias:

```bash
./bin/pumble alias remove --alias ann-m
```

## 6. Preview and send messages

Preview a direct message:

```bash
./bin/pumble message send-dm --target ann --text "hi @AnnMorrison" --preview
```

Send a multi-user DM:

```bash
./bin/pumble message send-dm-group \
  --email ann@example.com \
  --email ben@example.com \
  --text "team sync in 10"
```

Preview a channel message:

```bash
./bin/pumble message send-channel \
  --target bot \
  --text "deploy complete for #marketing_team" \
  --preview --json
```

Expected result:

- preview runs full resolution and returns no remote mutation
- live send reports the final canonical target that was used
- mention-like tokens remain exactly as authored in the message body

## 7. Inspect messages and threads

Channel history:

```bash
./bin/pumble message history --channel-name bot --limit 20 --json
```

Channel search:

```bash
./bin/pumble message search --channel-name bot --query deploy
```

Thread inspection:

```bash
./bin/pumble thread get --channel-name bot --message-id m_root --json
```

Expected result:

- output includes explicit message-reference fields
- visible reactions and files are preserved when upstream exposes them
- thread output preserves root and ordered reply relationships

## 8. Perform follow-up actions safely

Preview a reply:

```bash
./bin/pumble message reply \
  --channel-name bot \
  --message-id m_root \
  --text "@here starting now" \
  --preview
```

Add a reaction:

```bash
./bin/pumble reaction add --channel-name bot --message-id m_root --emoji :white_check_mark:
```

Edit a message:

```bash
./bin/pumble message edit --channel-name bot --message-id m_123 --text "corrected text"
```

Delete a message:

```bash
./bin/pumble message delete --channel-name bot --message-id m_123 --preview --json
```

## 9. Download a file from an inspected message

```bash
./bin/pumble file download \
  --channel-name bot \
  --message-id m_123 \
  --file-index 1 \
  --output /tmp/design.pdf \
  --json
```

Expected result:

- the CLI reports whether desktop or browser session storage was used
- failure clearly distinguishes session/auth, file-selection, and local destination problems

## 10. Upload a file

Upload to a channel message:

```bash
./bin/pumble file upload \
  --channel-name bot \
  --file ./design.pdf \
  --text "latest draft"
```

Alias-backed channel upload uses the same target surface:

```bash
./bin/pumble file upload \
  --channel-target bot \
  --file ./design.pdf \
  --text "latest draft"
```

Upload to a thread reply:

```bash
./bin/pumble file upload \
  --channel-name bot \
  --message-id m_root \
  --file ./design.pdf \
  --text "reply with attachment"
```

Upload to a direct message:

```bash
./bin/pumble file upload \
  --email ann@example.com \
  --file ./design.pdf \
  --text "sharing the file here"
```

Expected result:

- local file validation happens before target resolution and any remote upload stage
- `file upload` is live-only in v1; `--preview` is not supported
- upload output identifies the target kind and final sent message reference
- failures identify the failing `uploadStage`; current values include `validate_local`, `resolve_session`, `resolve_target`, `get_upload_token`, `upload_bytes`, `finalize_upload`, and the target-specific final send stages
- JSON output includes `sessionSource` for session-backed transfer commands

## Verification checklist

- credential selection prefers `PUMBLE_API_KEY` when both env and saved credentials exist
- ambiguous alias or target inputs fail before remote mutation
- all in-scope messaging mutation commands support preview
  - `file upload` remains live-only and must reject `--preview`
- all core commands support `--json`
- history/search/thread outputs expose explicit message references
- file download and upload only succeed when compatible local session access is present
