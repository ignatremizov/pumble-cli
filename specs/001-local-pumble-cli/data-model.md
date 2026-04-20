# Data Model: Local Pumble API CLI

## Overview

The feature uses a small local data model plus structured transient models for resolution, inspection, and message/file actions. Persisted data stays local to the operator; remote Pumble data is represented as canonical references and visibility-scoped snapshots.

## Persisted Local Models

### 1. CLI Profile

Represents the one saved local Pumble context.

| Field | Type | Required | Notes |
|---|---|---:|---|
| `apiBaseURL` | string | yes | Defaults to the addon API base unless overridden for testing. |
| `savedApiKey` | string | no | Persisted credential; only read if file and directory permissions are valid. |
| `workspaceLabel` | string | no | Human-facing label for the saved context. |
| `createdAt` | RFC3339 timestamp | yes | Local metadata. |
| `updatedAt` | RFC3339 timestamp | yes | Local metadata. |

**Validation rules**

- Exactly one saved profile is supported.
- Secret-bearing storage requires `0700` parent directory permissions and `0600` file permissions.
- Environment variable override wins over `savedApiKey` for a given invocation.
- Persisted config roots, profile files, and alias catalogs must stay inside non-symlinked locally owned paths; symlinked config directories, symlinked files, non-regular files, or ownership/permission violations invalidate the saved profile for command use.

### 2. Alias Entry

Represents one locally managed shorthand for a canonical user or channel target.

| Field | Type | Required | Notes |
|---|---|---:|---|
| `alias` | string | yes | Original user-entered alias. |
| `normalizedAlias` | string | yes | Lowercased and trimmed key used for deterministic matching. |
| `kind` | enum(`user`,`channel`) | yes | Alias target kind. |
| `canonicalUserID` | string | no | Used for user aliases. |
| `canonicalEmail` | string | no | Optional user identity detail. |
| `canonicalChannelID` | string | no | Used for channel aliases. |
| `canonicalChannelName` | string | no | Optional channel identity detail. |
| `displayName` | string | no | Local display metadata used in explanations and shorthand matching. |
| `shorthandKeys` | []string | no | Derived normalized first-name or other deterministic shorthand keys for user aliases only. |
| `createdAt` | RFC3339 timestamp | yes | Local metadata. |
| `updatedAt` | RFC3339 timestamp | yes | Local metadata. |

**Validation rules**

- `normalizedAlias` must be unique across all entries.
- User shorthand matching is allowed only for user aliases and only when it resolves to exactly one person.
- Canonical identifiers always take precedence over alias lookup.
- Post-normalization collisions are treated as ambiguity, not silent deduplication.

## Runtime Models

### 3. Credential Source

Describes the active addon-API auth source for one command run.

| Field | Type | Notes |
|---|---|---|
| `kind` | enum(`env`,`saved`) | Source selection result. |
| `secretPresent` | bool | Internal diagnostic only. |
| `displayLabel` | string | Safe diagnostic label for output. |

**Trust rules**

- `saved` credentials are only eligible when the config root, parent directories, and secret-bearing files satisfy the documented local ownership and permission checks.
- `env` credentials can override the saved secret, but saved profile metadata may still be consulted when it remains readable and trusted. If saved metadata exists but is unreadable or untrusted, addon-backed commands fail instead of silently falling back to the default addon base URL.

### 4. Session Source

Describes the active local session store used for file transfer.

| Field | Type | Notes |
|---|---|---|
| `kind` | enum(`desktop`,`browser`) | Desktop is preferred; browser is fallback. |
| `storeType` | enum(`electron-leveldb`,`chromium-leveldb`,`firefox-local-storage`) | Concrete backing store. |
| `authToken` | string | Internal only; never rendered. |
| `cookieHeader` | string | Internal only; never rendered. |
| `workspaceID` | string | Captured when derivable from session payloads. |
| `workspaceUserID` | string | Captured when derivable from session payloads. |

### 5. Resolution Result

Captures the output of turning user input into a canonical target or actionable reference.

| Field | Type | Notes |
|---|---|---|
| `input` | string | Original user input. |
| `inputKind` | string | E.g. `email`, `userId`, `channel`, `alias`, `message-ref`. |
| `resolutionSource` | enum(`canonical`,`alias`,`lookup`,`explicit`) | How resolution succeeded. |
| `status` | enum(`resolved`,`ambiguous`,`not_found`,`invalid`,`inaccessible`) | Safe pre-mutation outcome. |
| `matches` | []ResolvedTarget | Included when ambiguity or list output is relevant. |
| `selectedInput` | string | Canonical selector echoed back after successful resolution when the CLI needs to preserve the exact acted-on selector. |
| `selected` | ResolvedTarget | The chosen canonical target when resolution succeeds. |
| `messageRef` | MessageReference | Present when resolution yields one actionable message reference rather than a broader target. |

### 6. Resolved Target

Canonical user, channel, or DM target produced by a successful resolution.

| Field | Type | Notes |
|---|---|---|
| `kind` | enum(`user`,`channel`,`dm`,`dm_group`) | |
| `userID` | string | For user targets. |
| `email` | string | Optional canonical user identity. |
| `channelID` | string | For channel targets. |
| `channelName` | string | For channel targets. |
| `conversationID` | string | For DM or group DM outputs when upstream exposes one. |
| `participants` | []ParticipantRef | Used for DM group confirmation. |
| `displayLabel` | string | Human-readable summary. |

### 7. Participant Reference

Represents one user in a DM or group DM result.

| Field | Type | Notes |
|---|---|---|
| `userID` | string | Canonical identifier when known. |
| `email` | string | Canonical email when known. |
| `displayName` | string | Visible display metadata. |
| `isSelf` | bool | Used to reject self-recipient requests before mutation. |

### 8. Message Reference

Explicit reference to one actionable message.

| Field | Type | Notes |
|---|---|---|
| `messageID` | string | Required. |
| `conversationKind` | enum(`channel`,`thread_reply`,`dm`,`dm_group`) | DM references exist only when returned by upstream, but inspection/search is channel-scoped in v1. |
| `channelID` | string | Required for channel and thread follow-up actions. |
| `channelName` | string | Optional but preferred for diagnostics. |
| `threadRootMessageID` | string | Set for replies when known. |
| `authorUserID` | string | Visibility-scoped author context. |
| `sentAt` | RFC3339 timestamp or epoch ms | Preserved when upstream exposes timing. |

### 9. Reaction Summary

Visible reaction metadata associated with an inspected message.

| Field | Type | Notes |
|---|---|---|
| `emoji` | string | Canonical emoji token or rendered string from upstream. |
| `count` | int | Current visible count. |
| `actorHasReacted` | bool or null | Null when upstream does not expose actor-specific state. |

### 10. File Reference

Visible file metadata associated with an inspectable message or reply.

| Field | Type | Notes |
|---|---|---|
| `fileID` | string | Optional upstream identifier. |
| `name` | string | Displayed file name. |
| `mimeType` | string | Visible MIME type when exposed. |
| `path` | string | Download locator when exposed; may still require session auth. |
| `thumbnails` | []string | Visible thumbnail locators. |
| `createdAt` | timestamp | Visible metadata only. |
| `updatedAt` | timestamp | Visible metadata only. |
| `locatorState` | enum(`present`,`missing`,`ambiguous`) | Whether download can proceed without extra selection or lookup. |

### 11. Inspected Message

Visibility-scoped message snapshot returned by history, search, or thread inspection.

| Field | Type | Notes |
|---|---|---|
| `ref` | MessageReference | Required. |
| `text` | string | Authored message text. |
| `authorDisplay` | string | Human-facing author detail. |
| `reactions` | []ReactionSummary | Visible reaction data only. |
| `files` | []FileReference | Visible file metadata only. |
| `filesExposed` | bool | True when upstream exposed file metadata arrays even if no actionable visible file references were present. |
| `isThreadRoot` | bool | Used by thread output. |
| `replyCount` | int or null | Visible metadata only. |

### 12. Thread View

Structured representation of one selected thread inspection result.

| Field | Type | Notes |
|---|---|---|
| `root` | InspectedMessage | Required. |
| `replies` | []InspectedMessage | Ordered visible replies. |
| `visibilityScope` | string | Explains that omitted replies may still exist upstream. |

### 13. Local File Input

Represents one local file chosen for upload.

| Field | Type | Notes |
|---|---|---|
| `path` | string | Original file path. |
| `absPath` | string | Normalized absolute path. |
| `name` | string | Basename used for upload. |
| `sizeBytes` | int64 | Used for validation and upload token request. |
| `mimeType` | string | Derived locally; defaults to `application/octet-stream`. |
| `readable` | bool | Must be true before any remote mutation. |

### 14. Message Action Request

Normalized request object for send/reply/react/edit/delete actions.

| Field | Type | Notes |
|---|---|---|
| `mode` | enum(`preview`,`live`) | Shared behavior for mutating flows. |
| `action` | enum(`send_dm`,`send_dm_group`,`send_channel`,`reply`,`react_add`,`react_remove`,`edit`,`delete`) | |
| `target` | ResolvedTarget or MessageReference | Depends on action. |
| `bodyText` | string | Used by compose actions. |
| `emoji` | string | Used by reaction flows. |
| `replacementText` | string | Used by edit flow. |

### 15. File Transfer Request

Normalized request object for file download or upload.

| Field | Type | Notes |
|---|---|---|
| `action` | enum(`download`,`upload`) | |
| `sessionSource` | SessionSource | Active source when resolved. |
| `messageRef` | MessageReference | For download provenance or upload reply target. |
| `fileRef` | FileReference | Required for download. |
| `localFile` | LocalFileInput | Required for upload. |
| `destinationPath` | string | Required for download. |
| `targetKind` | enum(`channel_message`,`channel_thread_reply`,`direct_message`) | Required for upload. |
| `uploadStage` | enum(`validate_local`,`resolve_session`,`resolve_target`,`get_upload_token`,`upload_bytes`,`finalize_upload`,`send_channel_message`,`send_thread_reply`,`send_direct_message`) | Used for stage-specific reporting and tests. |

## State Transitions

### Credential selection

```text
Start
  -> explicit --api-key present? yes -> ActiveCredential(env)
      -> empty after trim? yes -> MissingCredential error (do not fall back to PUMBLE_API_KEY)
  -> no -> PUMBLE_API_KEY present? yes -> ActiveCredential(env)
  -> no -> saved profile present?
      -> no -> MissingCredential error
      -> yes -> permissions valid?
          -> no -> InvalidCredentialStorage error
          -> yes -> ActiveCredential(saved)
```

### Target resolution

```text
Raw input
  -> canonical identifier parser matches? yes -> resolved canonical target
  -> no -> alias lookup
      -> exactly one match -> resolved alias target
      -> zero matches -> optional upstream lookup/list or not_found
      -> multiple matches -> ambiguous
```

### Preview/live mutation flow

```text
Normalize request
  -> resolve credential source
  -> resolve target or message reference
  -> validate action preconditions
  -> preview mode?
      -> yes -> emit resolved action, stop before adapter mutation
      -> no -> perform adapter mutation, emit acted-on canonical reference
```

### File download flow

```text
Inspect message output
  -> choose one visible file reference
  -> validate retrievable locator/path
  -> resolve session source (desktop first, browser fallback)
  -> validate local destination
  -> download bytes
  -> persist file
  -> emit success or stage-specific failure
```

### File upload flow

```text
Select local file
  -> validate readability and single-file input
  -> resolve session source
  -> determine upload target (channel message, thread reply, direct message)
  -> resolve canonical upload target context
  -> get upload token
  -> upload bytes to file host
  -> finalize uploaded file
  -> if channel message:
       send channel message with attached file
     else if thread reply:
       send thread reply with attached file
     else if direct message:
       send direct message with attached file
  -> emit success or stage-specific failure
```

## Invariants

- The CLI never stores aliases in remote Pumble state.
- The CLI never exposes credential secrets, session tokens, or raw cookie values in output.
- Canonical identifiers win over aliases when input could match both.
- Any ambiguity, not-found, or access problem blocks remote mutation.
- File download never implies addon-API-only authorization.
- File upload never reports success until the final send stage succeeds.
