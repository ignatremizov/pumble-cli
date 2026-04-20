# JSON Output Contract

## Shared envelope

All commands that support `--json` return the same top-level envelope.

```json
{
  "ok": true,
  "command": "message send-channel",
  "mode": "live",
  "credentialSource": "saved",
  "sessionSource": null,
  "data": {},
  "error": null
}
```

## Top-level fields

| Field | Type | Notes |
|---|---|---|
| `ok` | boolean | `true` on success, `false` on failure. |
| `command` | string | Stable command identifier. Help responses use `help` for root help and `help <command path>` for targeted help. |
| `mode` | string | `inspect`, `preview`, `live`, or `validate`. |
| `credentialSource` | string or null | `env`, `saved`, or `null` when the command does not use addon auth or no credential source has been resolved yet. The field remains present even when the value is `null`. |
| `sessionSource` | object or null | Always present in the top-level envelope. Non-transfer commands return `null`; session-backed file transfer commands return the active session source when one was resolved. |
| `data` | object or null | Success payload. |
| `error` | object or null | Failure payload. |

## `sessionSource` object

```json
{
  "kind": "desktop",
  "storeType": "electron-leveldb"
}
```

## Error object

```json
{
  "code": "target_ambiguous",
  "message": "target input matched multiple aliases",
  "stage": "resolution",
  "details": {
    "input": "ann"
  }
}
```

| Field | Type | Notes |
|---|---|---|
| `code` | string | Stable machine-readable code. |
| `message` | string | Human-actionable explanation. |
| `stage` | string | `config`, `auth`, `resolution`, `preview`, `remote`, `download`, `upload`, or `local_fs`. |
| `details` | object | Optional context safe for logs and scripts. Staged file-upload failures include `uploadStage`; this includes local-file validation once the request has entered the upload workflow (`validate_local`), but auth/config failures that occur before staged upload handling may omit it. Stable `uploadStage` values are `validate_local`, `resolve_session`, `resolve_target`, `get_upload_token`, `upload_bytes`, `finalize_upload`, `send_channel_message`, `send_thread_reply`, and `send_direct_message`. File-transfer auth failures may also include `attempts` describing each probed local session source. |

## Core success payload shapes

### Placeholder payload

`pumble --json` and namespace probes such as `pumble user --json` return a stable placeholder payload until a concrete subcommand is selected. The top-level `command` field is `"pumble"` for the root probe and the namespace identifier for namespace probes.

```json
{
  "status": "placeholder",
  "message": "Select a concrete subcommand.",
  "availableSubcommands": ["list", "lookup"]
}
```

| Field | Type | Notes |
|---|---|---|
| `status` | string | Always `"placeholder"` for root and namespace probes. |
| `message` | string | Stable instructional text for interactive callers. |
| `availableSubcommands` | array of strings | Visible child commands, excluding hidden/internal commands. |

### Help payload

```json
{
  "topic": "help message send-dm",
  "usage": "pumble message send-dm (--email <email> | --user-id <id> | --target <target>) --text <text>",
  "short": "Send one direct message",
  "availableSubcommands": []
}
```

| Field | Type | Notes |
|---|---|---|
| `topic` | string | Stable help command identifier, matching the top-level `command` field. |
| `usage` | string | User-facing usage line with the `pumble` prefix and any `[command]` grammar for namespace commands. |
| `short` | string | Short command description. |
| `availableSubcommands` | array of strings | Visible subcommands for namespace commands, or an empty array for leaf commands. |

### Resolution result

```json
{
  "input": "bot",
  "resolutionSource": "alias",
  "selected": {
    "kind": "channel",
    "channelId": "68e65fd5b94c5e5900e302b5",
    "channelName": "bot",
    "displayLabel": "#bot"
  }
}
```
Canonical opaque channel identifiers use the documented upstream channel ID values, for example 24-character hex IDs such as `"68e65fd5b94c5e5900e302b5"`.

### User discovery payload

```json
{
  "query": "ann",
  "users": [
    {
      "id": "u_123",
      "email": "ann@example.com",
      "name": "Ann Morrison"
    }
  ],
  "visibilityScope": "visible subset only"
}
```

### Conversation discovery payload

```json
{
  "kind": "all",
  "query": "bot",
  "conversations": [
    {
      "kind": "channel",
      "conversationId": "c_123",
      "channelId": "c_123",
      "channelName": "bot",
      "displayLabel": "#bot"
    },
    {
      "kind": "dm",
      "conversationId": "dm_456",
      "displayLabel": "DM (Ann Morrison <ann@example.com>, Bob Jones <bob@example.com>)",
      "participants": [
        {
          "userId": "u_1",
          "displayName": "Ann Morrison",
          "email": "ann@example.com"
        },
        {
          "userId": "u_2",
          "displayName": "Bob Jones",
          "email": "bob@example.com"
        }
      ]
    }
  ],
  "visibilityScope": "visible subset only"
}
```

For non-channel conversations such as `kind=dm` or `kind=dm_group`, channel-only fields like `channelId` and `channelName` remain absent.
When visible participant objects are only partially enriched, non-channel conversation rows may still include `participantIds` as the stable fallback even when some `participants` display metadata is absent.

### Config payloads

`config init`

```json
{
  "configDir": "/home/user/.config/pumble-cli",
  "profilePath": "/home/user/.config/pumble-cli/profile.json",
  "workspaceLabel": "primary",
  "savedCredentialPresent": true,
  "apiBaseURL": "https://pumble-api-keys.addons.marketplace.cake.com"
}
```

`config show`

```json
{
  "configDir": "/home/user/.config/pumble-cli",
  "profilePath": "/home/user/.config/pumble-cli/profile.json",
  "workspaceLabel": "primary",
  "savedCredentialPresent": true,
  "apiBaseURL": "https://pumble-api-keys.addons.marketplace.cake.com",
  "credentialSource": "saved"
}
```

`config validate`

```json
{
  "configDir": "/home/user/.config/pumble-cli",
  "profilePath": "/home/user/.config/pumble-cli/profile.json",
  "workspaceLabel": "primary",
  "savedCredentialUsable": true,
  "apiBaseURL": "https://pumble-api-keys.addons.marketplace.cake.com",
  "credentialSource": "saved",
  "valid": true
}
```

### Alias payloads

```json
{
  "operation": "added",
  "entry": {
    "alias": "ann",
    "normalizedAlias": "ann",
    "kind": "user",
    "canonicalUserID": "u_123",
    "canonicalEmail": "ann@example.com",
    "displayName": "Ann Morrison",
    "shorthandKeys": [
      "ann"
    ]
  }
}
```

`alias list` returns:

```json
{
  "entries": [
    {
      "alias": "ann",
      "normalizedAlias": "ann",
      "kind": "user",
      "canonicalUserID": "u_123",
      "canonicalEmail": "ann@example.com",
      "displayName": "Ann Morrison",
      "shorthandKeys": [
        "ann"
      ]
    }
  ]
}
```

### User lookup payload

```json
{
  "query": "ann",
  "status": "resolved",
  "selected": {
    "id": "u_123",
    "email": "ann@example.com",
    "name": "Ann Morrison"
  },
  "visibilityScope": "visible subset only"
}
```

### Conversation lookup payload

```json
{
  "kind": "channel",
  "query": "bot",
  "status": "resolved",
  "selected": {
    "kind": "channel",
    "conversationId": "c_123",
    "channelId": "c_123",
    "channelName": "bot",
    "displayLabel": "#bot"
  },
  "visibilityScope": "visible subset only"
}
```

### Message reference

```json
{
  "messageId": "m_123",
  "conversationKind": "channel",
  "channelId": "c_123",
  "channelName": "bot",
  "authorUserId": "u_123",
  "sentAt": "2026-04-18T12:00:00Z"
}
```

`threadRootMessageId` is omitted for non-thread messages and present only when the reference points at, or was derived from, a visible thread reply/root relationship.

### File reference

```json
{
  "fileId": "f_123",
  "name": "design.pdf",
  "mimeType": "application/pdf",
  "path": "https://files.pumble.com/...",
  "thumbnails": [],
  "locatorState": "present"
}
```

`locatorState` is visibility-scoped and may be `present`, `missing`, or `ambiguous`. `present` means the visible metadata exposed a concrete downloadable locator such as `path`. `ambiguous` means visible metadata was preserved, but no unique actionable follow-up target could be inferred from duplicate-looking weak references.

### Direct-message send payload

```json
{
  "preview": true,
  "resolution": {
    "input": "ann",
    "inputKind": "target",
    "selectedInput": "u_123",
    "resolutionSource": "lookup",
    "status": "resolved",
    "selected": {
      "kind": "user",
      "userId": "u_123",
      "email": "ann@example.com",
      "displayLabel": "Ann Morrison <ann@example.com>"
    }
  },
  "target": {
    "kind": "user",
    "userId": "u_123",
    "email": "ann@example.com",
    "displayLabel": "Ann Morrison <ann@example.com>"
  },
  "text": "hello"
}
```

### Channel-send payload

```json
{
  "preview": false,
  "resolution": {
    "input": "bot",
    "inputKind": "target",
    "selectedInput": "c_123",
    "resolutionSource": "alias",
    "status": "resolved",
    "selected": {
      "kind": "channel",
      "channelId": "c_123",
      "channelName": "bot"
    }
  },
  "target": {
    "kind": "channel",
    "channelId": "c_123",
    "channelName": "bot"
  },
  "text": "deploy complete",
  "message": {
    "messageId": "m_123",
    "conversationKind": "channel",
    "channelId": "c_123",
    "channelName": "bot"
  }
}
```

### Direct-message-group payload

```json
{
  "preview": false,
  "inputKind": "email",
  "inputs": [
    "ann@example.com",
    "ben@example.com"
  ],
  "resolutionSource": "explicit",
  "target": {
    "kind": "dm_group",
    "participants": [
      {
        "userId": "u_123",
        "email": "ann@example.com",
        "displayName": "Ann Morrison"
      },
      {
        "userId": "u_456",
        "email": "ben@example.com",
        "displayName": "Ben Carter"
      }
    ],
    "displayLabel": "Ann Morrison <ann@example.com>, Ben Carter <ben@example.com>"
  },
  "text": "team sync in 10"
}
```

### Thread payload

```json
{
  "root": {
    "ref": {
      "messageId": "m_root",
      "conversationKind": "channel",
      "channelId": "c_123",
      "channelName": "bot"
    },
    "text": "root text"
  },
  "replies": [
    {
      "ref": {
        "messageId": "m_reply",
        "conversationKind": "thread_reply",
        "channelId": "c_123",
        "channelName": "bot",
        "threadRootMessageId": "m_root"
      },
      "text": "reply text"
    }
  ],
  "visibilityScope": "visible replies only"
}
```

### File-download payload

```json
{
  "message": {
    "messageId": "m_123",
    "conversationKind": "channel",
    "channelId": "c_123",
    "channelName": "bot"
  },
  "file": {
    "fileId": "f_123",
    "name": "design.pdf",
    "mimeType": "application/pdf",
    "path": "https://files.pumble.com/...",
    "locatorState": "present"
  },
  "savedTo": "/tmp/design.pdf"
}
```

### File-download payload

```json
{
  "message": {
    "messageId": "m_123",
    "conversationKind": "channel",
    "channelId": "c_123",
    "channelName": "bot"
  },
  "file": {
    "fileId": "f_123",
    "name": "design.pdf",
    "mimeType": "application/pdf",
    "path": "https://files.pumble.com/...",
    "locatorState": "present"
  },
  "savedTo": "/tmp/design.pdf"
}
```

### File-upload payload

Channel message:

```json
{
  "targetKind": "channel_message",
  "localFile": {
    "path": "/home/me/design.pdf",
    "name": "design.pdf",
    "sizeBytes": 15453,
    "mimeType": "application/pdf"
  },
  "file": {
    "fileId": "f_123",
    "name": "design.pdf",
    "mimeType": "application/pdf",
    "path": "https://files.pumble.com/..."
  },
  "message": {
    "messageId": "m_123",
    "conversationKind": "channel",
    "channelId": "c_123",
    "channelName": "bot"
  }
}
```

Channel thread reply:

```json
{
  "targetKind": "channel_thread_reply",
  "localFile": {
    "path": "/home/me/design.pdf",
    "name": "design.pdf",
    "sizeBytes": 15453,
    "mimeType": "application/pdf"
  },
  "file": {
    "fileId": "f_123",
    "name": "design.pdf",
    "mimeType": "application/pdf",
    "path": "https://files.pumble.com/..."
  },
  "message": {
    "messageId": "m_reply",
    "conversationKind": "thread_reply",
    "channelId": "c_123",
    "channelName": "bot",
    "threadRootMessageId": "m_root"
  }
}
```

Direct message:

```json
{
  "targetKind": "direct_message",
  "localFile": {
    "path": "/home/me/design.pdf",
    "name": "design.pdf",
    "sizeBytes": 15453,
    "mimeType": "application/pdf"
  },
  "file": {
    "fileId": "f_123",
    "name": "design.pdf",
    "mimeType": "application/pdf",
    "path": "https://files.pumble.com/..."
  },
  "message": {
    "messageId": "m_dm",
    "conversationKind": "dm"
  }
}
```

### History result payload

```json
{
  "channel": {
    "channelId": "c_123",
    "channelName": "bot"
  },
  "visibilityScope": "visible subset only",
  "messages": [
    {
      "ref": {
        "messageId": "m_123",
        "conversationKind": "channel",
        "channelId": "c_123",
        "channelName": "bot"
      },
      "text": "hello",
      "authorDisplay": "Ann Morrison",
      "reactions": [],
      "filesExposed": true
    }
  ]
}
```

### Search result payload

```json
{
  "channel": {
    "channelId": "c_123",
    "channelName": "bot"
  },
  "query": "deploy",
  "visibilityScope": "visible subset only",
  "messages": [
    {
      "ref": {
        "messageId": "m_123",
        "conversationKind": "channel",
        "channelId": "c_123",
        "channelName": "bot"
      },
      "text": "hello",
      "authorDisplay": "Ann Morrison",
      "reactions": [],
      "filesExposed": true
    }
  ]
}
```

When upstream message payloads explicitly expose file metadata arrays but those arrays contain no visible file references, inspected message objects set `filesExposed: true` and omit `files`.

### Thread payload

```json
{
  "root": {
    "ref": {
      "messageId": "m_root",
      "conversationKind": "channel",
      "channelId": "c_123",
      "channelName": "bot"
    },
    "text": "root"
  },
  "replies": [
    {
      "ref": {
        "messageId": "m_reply",
        "conversationKind": "thread_reply",
        "channelId": "c_123",
        "channelName": "bot",
        "threadRootMessageId": "m_root"
      },
      "text": "reply"
    }
  ],
  "visibilityScope": "visible replies only"
}
```

Thread replies must retain the explicit `threadRootMessageId` link to the selected root in both success payloads and any derived follow-up automation.

### Reply payload

```json
{
  "preview": false,
  "resolution": {
    "input": "m_root",
    "inputKind": "message-ref",
    "resolutionSource": "explicit",
    "status": "resolved",
    "messageRef": {
      "messageId": "m_root",
      "conversationKind": "channel",
      "channelId": "c_123",
      "channelName": "bot"
    }
  },
  "message": {
    "messageId": "m_root",
    "conversationKind": "channel",
    "channelId": "c_123",
    "channelName": "bot"
  },
  "text": "@channel deploy complete",
  "reply": {
    "messageId": "m_reply",
    "conversationKind": "thread_reply",
    "channelId": "c_123",
    "channelName": "bot",
    "threadRootMessageId": "m_root"
  }
}
```

### Reaction payload

```json
{
  "preview": true,
  "action": "remove",
  "resolution": {
    "input": "m_123",
    "inputKind": "message-ref",
    "resolutionSource": "explicit",
    "status": "resolved",
    "messageRef": {
      "messageId": "m_123",
      "conversationKind": "channel",
      "channelName": "bot"
    }
  },
  "message": {
    "messageId": "m_123",
    "conversationKind": "channel",
    "channelName": "bot"
  },
  "emoji": ":wave:"
}
```

### Message edit payload

```json
{
  "preview": false,
  "resolution": {
    "input": "m_123",
    "inputKind": "message-ref",
    "resolutionSource": "explicit",
    "status": "resolved",
    "messageRef": {
      "messageId": "m_123",
      "conversationKind": "channel",
      "channelId": "c_123",
      "channelName": "bot"
    }
  },
  "message": {
    "messageId": "m_123",
    "conversationKind": "channel",
    "channelId": "c_123",
    "channelName": "bot"
  },
  "text": "replacement"
}
```

### Message delete payload

```json
{
  "preview": true,
  "resolution": {
    "input": "m_123",
    "inputKind": "message-ref",
    "resolutionSource": "explicit",
    "status": "resolved",
    "messageRef": {
      "messageId": "m_123",
      "conversationKind": "channel",
      "channelId": "c_123"
    }
  },
  "message": {
    "messageId": "m_123",
    "conversationKind": "channel",
    "channelId": "c_123"
  }
}
```

## Failure guarantees

- JSON mode returns the same envelope on pre-mutation validation failures and post-request remote failures.
- Ambiguity failures include enough context in `details` for scripts or users to pick a precise follow-up input.
- File-transfer failures include the failing stage so partial progress is not mistaken for full success.
- Successful delete responses identify the deleted message reference but must not claim any attached file is still retrievable unless a fresh retrieval check actually succeeded.
- Reply and reaction payloads preserve explicit channel message references; they do not collapse follow-up targets into opaque combined tokens.
