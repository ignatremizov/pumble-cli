# Feature Specification: Local Pumble API CLI

**Feature Branch**: `[001-local-pumble-cli]`  
**Created**: 2026-04-18  
**Status**: Approved  
**Input**: User description: "Expand the local Pumble API CLI specification beyond a DM-only v1 so it covers the broader messaging surface needed for the Pumble API integration, including direct messages, channel messaging, discovery/list flows, replies, reactions, configuration, aliases, and preview/structured output."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Send a direct message to one known user or a deliberate DM group (Priority: P1)

As a Codex CLI user, I want to send a direct Pumble message from my terminal to one teammate or a deliberate multi-user DM target using canonical or safely resolved recipients so that I can complete person-to-person and small-group communication workflows without relying on MCP or a hosted bridge.

**Why this priority**: Direct messaging remains the highest-value user outcome and the most basic proof that the local CLI can perform useful work against Pumble for both individual and small-group coordination.

**Independent Test**: Can be fully tested by configuring the CLI with a valid local Pumble API key, sending a message to a recipient by `email` or `userId` or to a deliberate multi-user DM using a supported homogeneous set of recipient `emails` or `userIds`, and verifying that the command either sends exactly one message to the intended DM target or stops safely before sending.

**Acceptance Scenarios**:

1. **Given** the CLI has valid local configuration and the user provides a valid recipient email, **When** the user runs the direct message command, **Then** the CLI sends the message to exactly one recipient and confirms the resolved target in the command output.
2. **Given** the CLI has valid local configuration and the user provides a valid recipient `userId`, **When** the user runs the direct message command, **Then** the CLI sends the message to exactly one recipient and confirms the resolved target in the command output.
3. **Given** the CLI has valid local configuration and the user provides a valid deliberate multi-user recipient set using supported recipient `emails` or `userIds`, **When** the user runs the group direct message command, **Then** the CLI sends the message to exactly one intended multi-user DM target and confirms the resolved participant set in the command output.
4. **Given** the user requests a dry-run or preview, **When** the user runs a direct message command, **Then** the CLI shows the resolved recipient or participant set and message intent without sending anything to Pumble.
5. **Given** the user provides a multi-user recipient set that mixes `emails` and canonical user identifiers in one request, **When** the user runs the group direct message command, **Then** the CLI rejects the request before sending and explains that one request must use one identifier type.
6. **Given** the user provides a multi-user recipient set that contains duplicate recipients after normalization or includes the caller as a recipient, **When** the user runs the group direct message command, **Then** the CLI rejects the request before sending and reports the specific safety validation failure.

---

### User Story 2 - Send a message to an existing channel (Priority: P1)

As a user who communicates in shared conversations, I want to post a message to an existing Pumble channel from the CLI so that I can automate or quickly trigger channel-based communication without leaving the terminal.

**Why this priority**: A Pumble CLI that only supports 1:1 DMs is too narrow for real-world use. Channel messaging is a core part of how teams use Pumble and is necessary for a coherent messaging CLI product.

**Independent Test**: Can be fully tested by identifying an accessible existing channel, sending a message to it using an exact channel name, `channelId`, or a safely resolved lookup result, and verifying that exactly one channel receives the message or that the command stops safely before sending.

**Acceptance Scenarios**:

1. **Given** the CLI has valid local configuration and the user provides a valid exact channel name or `channelId`, **When** the user runs the channel message command, **Then** the CLI posts the message to exactly one existing channel and confirms the resolved channel in the command output.
2. **Given** the user identifies a channel through channel lookup or a saved local alias, **When** the user runs the channel message command, **Then** the CLI resolves the channel to one documented upstream channel target before sending.
3. **Given** the user requests a dry-run or preview, **When** the user runs the channel message command, **Then** the CLI shows the resolved channel and message intent without sending anything to Pumble.

---

### User Story 3 - Compose messages that include supported mentions (Priority: P2)

As a user composing Pumble messages from the CLI, I want to include supported Pumble mention syntax in channel posts, replies, and direct messages so that recipients get normal Pumble mention or channel-link behavior when upstream allows it and my authored text remains intact when it does not.

**Why this priority**: Mentions are part of practical day-to-day messaging, but they build on the more fundamental ability to send and reply to messages first.

**Independent Test**: Can be fully tested by previewing and sending in-scope message bodies that include documented mention forms across one-to-one DMs, multi-user DMs, channel posts, and channel replies, then verifying that the CLI preserves the authored text, keeps alias resolution separate from message-body content, and does not over-promise notification behavior that depends on Pumble context or permissions.

**Acceptance Scenarios**:

1. **Given** the user composes a channel message containing a workspace-member mention or channel link such as `@AnnMorrison` or `#marketing_team`, **When** the user runs the channel message command, **Then** the CLI treats that syntax as in-scope message content and preserves it in preview and live send flows.
2. **Given** the user composes a reply in a channel thread containing `@channel`, `@here`, or a user-group mention, **When** the user runs the reply command, **Then** the CLI treats those mention forms as in-scope reply content and does not reject them merely because they are mention tokens.
3. **Given** the user composes a one-to-one or multi-user direct message containing a workspace-member mention or a channel link, **When** the user runs the direct message command, **Then** the CLI preserves the authored mention or link text as part of the message body while still resolving the DM target independently.
4. **Given** the user includes `@channel`, `@here`, or a user-group mention whose notification behavior depends on workspace permissions, plan level, or conversation context, **When** the user previews or sends the message, **Then** the CLI does not promise that recipients will be notified and does not fail solely because Pumble may render the token as plain text.
5. **Given** the message body contains text that resembles a saved local alias or shorthand, **When** the user previews or sends an in-scope message, **Then** the CLI does not expand or rewrite that body text into a mention, channel link, or different remote identifier.
6. **Given** the message body contains an inline mention-like or channel-link-like token that the CLI cannot verify against visible upstream entities, **When** the user previews or sends an otherwise valid in-scope message, **Then** the CLI preserves that body text as authored and does not block solely because it cannot locally validate the inline token.

---

### User Story 4 - Discover users, channels or DMs, and inspect channel history (Priority: P2)

As a user, I want to list and inspect users, channels, DMs, recent channel messages, and channel search results exposed by the configured CLI surface so that I can find canonical targets and obtain the message references needed for follow-up actions that are actually supported upstream.

**Why this priority**: Broader messaging workflows depend on discovery. Without lookup and inspection flows, users must already know upstream identifiers and message references, which makes the tool impractical for everyday CLI use.

**Independent Test**: Can be fully tested by listing users, listing accessible channels/DMs, inspecting recent messages in a selected accessible channel, searching messages within a selected accessible channel, and verifying that the CLI returns canonical identifiers and actionable message references in both human-readable and machine-readable formats.

**Acceptance Scenarios**:

1. **Given** the user needs a canonical user target, **When** the user runs a user lookup or list command, **Then** the CLI returns matching accessible users with enough identifying detail to choose the correct person.
2. **Given** the user needs a canonical conversation target, **When** the user runs a channel or conversation lookup/list command, **Then** the CLI returns accessible channels and DMs with enough identifying detail to choose the correct conversation.
3. **Given** the user needs to reply to, react to, edit, delete, or download a file from a specific message, **When** the user inspects recent messages for a selected inspectable channel, **Then** the CLI returns explicit message-reference fields and message metadata sufficient to identify the intended message, including the message identifier, the channel context needed for follow-up actions, any visible reaction summary exposed upstream, and any visible file or attachment metadata exposed upstream for that message, including `files` entry details such as file identifier, name, MIME type, `path`, thumbnails, and timestamps when those fields are available.
4. **Given** the user knows part of a message body or wants to locate prior discussion in one accessible channel, **When** the user runs a channel message-search query, **Then** the CLI returns matching channel messages for that selected channel with the same explicit message-reference fields needed for reply, reaction, edit/delete, or file-download follow-up, plus any visible reaction summary and visible file or attachment metadata exposed upstream for those messages, including `files` entry details such as file identifier, name, MIME type, `path`, thumbnails, and timestamps when those fields are available.
5. **Given** the user requests structured output with `--json`, **When** the user runs a lookup, history, or search command, **Then** the CLI returns machine-readable results that preserve canonical identifiers and explicit message-reference fields rather than only a summarized human-readable reference.

---

### User Story 5 - Inspect a message thread as a first-class workflow (Priority: P2)

As a user working from the terminal, I want to inspect a selected message thread explicitly so that I can understand the thread root, the visible replies, and the follow-up-ready message references before deciding whether to reply, react, edit, delete, or download files from that thread context.

**Why this priority**: Thread inspection is a distinct user workflow, not just a hidden implementation detail of replying. Users need trustworthy thread context before taking follow-up actions.

**Independent Test**: Can be fully tested by selecting a valid inspectable thread root message reference, fetching the thread view, and verifying that the CLI returns the root message, ordered visible replies, explicit reply-to-root relationships, and actionable message references in both human-readable and machine-readable formats.

**Acceptance Scenarios**:

1. **Given** the user has a valid inspectable thread-root message reference, **When** the user runs the thread inspection command, **Then** the CLI returns the thread root context together with the ordered visible replies and enough metadata to distinguish the root from each reply.
2. **Given** the thread root currently has no visible replies, **When** the user runs the thread inspection command, **Then** the CLI still returns the thread root context and an explicit empty-replies result rather than failing or implying that the thread could not be inspected.
3. **Given** the upstream response includes reaction data, files, or attachments for the thread root or replies, **When** the user runs the thread inspection command, **Then** the CLI preserves that visible reaction summary and visible file or attachment metadata for the root and each reply where available, including `files` entry details such as file identifier, name, MIME type, `path`, thumbnails, and timestamps when those fields are exposed upstream.
4. **Given** the user wants to act on a specific reply instead of the root, **When** the user inspects the thread, **Then** the CLI exposes explicit message-reference fields for each visible reply and preserves the relationship between each reply and the root so downstream follow-up actions target the intended message.
5. **Given** the user requests structured output with `--json`, **When** the user runs the thread inspection command, **Then** the CLI returns a machine-readable thread view that preserves root and reply references, ordering, and visibility-scoped metadata rather than flattening the thread into unstructured text.
6. **Given** the referenced thread root is missing, inaccessible, or no longer retrievable as a thread root, **When** the user attempts thread inspection, **Then** the CLI fails safely with an actionable error and does not imply that the returned data is complete.

---

### User Story 6 - Reply to, react to, or remove a reaction from an existing channel message (Priority: P2)

As a user continuing an existing channel discussion, I want to reply to a channel message, add a reaction, or remove my reaction from the CLI so that I can follow up on prior discussion without switching to the desktop or web app.

**Why this priority**: Reply and reaction actions are part of the documented messaging surface and turn the CLI from a send-only tool into a practical conversation-follow-up tool.

**Independent Test**: Can be fully tested by selecting an existing message reference from an accessible channel, issuing a reply, add-reaction, or remove-reaction action, and verifying that the follow-up is attached to the intended channel message or that the CLI stops safely before mutating anything.

**Acceptance Scenarios**:

1. **Given** the user has a valid reference to an existing message in an accessible channel, **When** the user runs a reply command, **Then** the CLI posts the reply against that message and confirms the acted-on message using the message identifier and channel context in the command output.
2. **Given** the user has a valid reference to an existing message in an accessible channel, **When** the user runs a reaction command with a valid emoji input, **Then** the CLI adds the reaction to that message and confirms the acted-on message using the message identifier and channel context in the command output.
3. **Given** the user has a valid reference to an existing message in an accessible channel and has previously added the specified reaction, **When** the user runs a reaction-removal command with a valid emoji input, **Then** the CLI removes that reaction from the intended message and confirms the acted-on message using the message identifier and channel context in the command output.
4. **Given** the user requests a dry-run or preview for a reply, reaction add, or reaction removal, **When** the user runs the command, **Then** the CLI shows the intended message reference and action without mutating anything in Pumble.
5. **Given** the referenced channel message is missing, inaccessible, or cannot be uniquely identified, **When** the user attempts a reply or reaction add/remove action, **Then** the CLI fails safely before making any remote change.
6. **Given** the requested reaction-removal target is not currently removable for that user or message state, **When** the user runs the reaction-removal command, **Then** the CLI returns an actionable error rather than implying that a removal occurred.

---

### User Story 7 - Edit or delete an existing message (Priority: P2)

As a user correcting or retracting a prior message, I want to edit or delete an existing message from the CLI so that I can maintain message accuracy without switching back to the product UI.

**Why this priority**: Edit and delete are first-class follow-up actions in the documented addon API surface and are a natural extension of message inspection and send flows.

**Independent Test**: Can be fully tested by selecting an existing actionable message reference, running an edit or delete command, and verifying that the intended message is changed or removed exactly once, or that the CLI stops safely before mutation when the reference or permissions are invalid.

**Acceptance Scenarios**:

1. **Given** the user has a valid editable message reference and replacement text, **When** the user runs the edit command, **Then** the CLI updates exactly that message and confirms the acted-on message using the message identifier and channel context in the command output.
2. **Given** the user requests a dry-run or preview for an edit, **When** the user runs the edit command, **Then** the CLI shows the intended message reference and replacement content without mutating anything in Pumble.
3. **Given** the user has a valid deletable message reference, **When** the user runs the delete command, **Then** the CLI deletes exactly that message and confirms the acted-on message reference in the command output.
4. **Given** the user requests a dry-run or preview for a delete, **When** the user runs the delete command, **Then** the CLI shows the intended message reference and destructive intent without mutating anything in Pumble.
5. **Given** the referenced message is missing, inaccessible, not uniquely identified, or no longer editable/deletable in the current upstream state, **When** the user attempts an edit or delete action, **Then** the CLI fails safely before making any unintended remote change and returns an actionable error.
6. **Given** the targeted message contains one or more uploaded files, **When** the user deletes that message, **Then** the CLI confirms deletion of the message but MUST NOT imply that the attached files will remain discoverable or downloadable afterward.

---

### User Story 8 - Transfer files with compatible local Pumble session access (Priority: P2)

As a user collaborating through Pumble from the terminal, I want to download shared files from inspectable messages and upload a local file into a supported conversation when the CLI has compatible local Pumble session access so that I can complete routine file-sharing workflows without leaving the CLI.

**Why this priority**: File upload is grounded by validated session-backed real-world flows, with the in-tree live captures currently covering the channel-message path while the thread-reply and direct-message final-send shapes remain inferred behind dedicated adapters and tests. File download is implemented around the same session-backed auth split and was validated during exploration/probing without a matching in-tree live capture yet. Both rely on local desktop/web session state rather than only on the documented addon `ApiKey` surface.

**Independent Test**: Can be fully tested by inspecting a message that exposes one or more visible file references with an unambiguous file object or `path`, running the file-download command on a machine that also has a compatible local Pumble desktop or web session for the backing file host, and verifying that the CLI either retrieves exactly the selected file to the requested destination or fails safely with an actionable error; and separately by uploading one local file into an in-scope channel message, channel-thread reply, and direct message from a machine with a compatible local Pumble desktop or web session and verifying that each sent message contains exactly that uploaded file.

**Acceptance Scenarios**:

1. **Given** message inspection exposes one or more visible downloadable file references, including an unambiguous file object or `path`, and the user has compatible local Pumble session access to the backing file host, **When** the user runs the file-download command for a selected file reference, **Then** the CLI downloads exactly that file to the requested local destination and confirms the saved result without implying unrelated files were downloaded.
2. **Given** the selected message exposes multiple visible files or attachments, **When** the user requests file download without uniquely identifying which file to retrieve, **Then** the CLI fails safely and asks for an unambiguous file selection rather than guessing.
3. **Given** the inspected message exposes visible file metadata but the user does not currently have a compatible local Pumble desktop or web session for file-host access, **When** the user attempts file download, **Then** the CLI returns an actionable error that does not imply the addon `ApiKey` alone should have been sufficient.
4. **Given** the file reference was once visible in message metadata but the remote file is no longer accessible because permissions changed, the backing URL expired, or the remote content was removed, **When** the user attempts file download, **Then** the CLI returns an actionable error and does not imply that the file was retrieved.
5. **Given** the download destination cannot be written safely, **When** the user attempts file download, **Then** the CLI returns an actionable local-destination error and does not imply that the transfer completed.
6. **Given** the user selects one readable local file, the target conversation type is supported by the validated session-backed transfer path, and the local machine has a compatible authenticated Pumble desktop or web session, **When** the user runs the file-upload send flow, **Then** the CLI validates the local file before remote mutation, uploads exactly that file, and sends the target message with that uploaded file attached.
7. **Given** the local file path is missing, unreadable, or not a single unambiguous file selection, **When** the user attempts file upload, **Then** the CLI fails before any remote mutation with an actionable local-input error.
8. **Given** the local file is valid but the compatible local Pumble desktop or web session is missing, expired, or cannot obtain the required upload token or file-host authorization, **When** the user attempts file upload, **Then** the CLI fails safely with an actionable session/auth error and does not imply that the addon `ApiKey` alone should have been sufficient.
9. **Given** the file bytes upload succeeds but the follow-up finalize, draft, or send step fails, **When** the user attempts file upload, **Then** the CLI reports the failing stage clearly and does not imply that the full message-send workflow completed.

---

### User Story 9 - Configure the CLI, manage aliases, and choose output modes (Priority: P3)

As a frequent CLI user, I want to configure one reusable local Pumble profile, manage local aliases, and choose preview or structured output behavior so that the tool is fast to use, scriptable, and safe in day-to-day workflows.

**Why this priority**: Configuration, alias management, and structured output make the CLI sustainable for repeated usage, but they are valuable only after the core messaging and inspection journeys exist.

**Independent Test**: Can be fully tested by completing setup with one API key saved in CLI-owned local config storage, reusing it across later commands, exercising a supported environment-variable override for a non-persistent invocation, verifying that the CLI identifies which credential source is active without exposing the secret, creating and editing local aliases, using aliases in lookup and send flows, and requesting structured output or dry-run mode across core commands.

**Acceptance Scenarios**:

1. **Given** no prior local configuration exists, **When** the user completes the CLI setup flow with a valid Pumble API key for one workspace context, **Then** later commands can reuse the saved credential from CLI-owned local configuration storage without requiring the same connection details on every invocation.
2. **Given** the user manages local aliases for known user or channel targets, **When** the user creates, updates, lists, or removes alias entries, **Then** the CLI persists those local alias changes independently of remote Pumble data.
3. **Given** a user alias or a unique shorthand derived from local alias metadata resolves to exactly one person, **When** the user uses that shorthand in a lookup or messaging command, **Then** the CLI resolves it successfully and reports the resolution source.
4. **Given** the user requests machine-readable output with `--json` for a core lookup, inspection, or messaging command, **When** the command succeeds or fails before mutation, **Then** the CLI returns structured output that preserves the relevant target, conversation, message, or file identifiers and the failure details when applicable.
5. **Given** a supported environment-variable credential override is present, **When** the user runs a command that needs authentication, **Then** the CLI uses that environment-supplied credential for the invocation and identifies the active source as the environment without printing the secret value.
6. **Given** both a saved local credential and a supported environment-variable credential override are present, **When** the user runs a command that needs authentication, **Then** the CLI prefers the environment-supplied credential for that invocation and makes that source selection clear without revealing the secret.
7. **Given** the saved local credential storage violates the documented local-only ownership or file-permission constraints, **When** the user runs a command that would otherwise use the saved credential, **Then** the CLI refuses to use that persisted credential and returns an actionable local-storage error.

### Edge Cases

- A first-name-only shorthand matches multiple local alias entries after normalization.
- A saved alias points to a user or channel that can no longer be resolved in the active Pumble context.
- A target input looks like both a local alias and a canonical identifier.
- Two saved aliases normalize to the same value even if their original spelling differs.
- A user lookup or conversation lookup returns multiple plausible matches for a friendly input that is not already canonical.
- A user, channel, or message exists upstream but is not accessible to the configured API key or current workspace permissions.
- The user can list a conversation but cannot post to it, reply in it, or add or remove reactions in it.
- A composed message includes `@channel`, `@here`, or a user-group mention in a context where the sender lacks permission, the workspace plan does not support that mention class, or Pumble otherwise renders the token as plain text.
- A direct message body contains `@channel` or `@here`, and the CLI must not imply channel-wide notification semantics outside a channel composition context.
- A reply or channel message includes `@channel` or `@here` in a larger channel, and the CLI must not depend on or reproduce product-UI warning modals as part of the required workflow.
- A message body contains text that matches a saved local alias or shorthand, but the user intends literal message content rather than target resolution.
- A composed message includes a channel link token such as `#marketing_team` for a channel that some participants cannot access.
- A composed message includes an inline `@member`, `@group`, or `#channel` token that the CLI cannot verify against the caller’s visible upstream users, groups, or channels.
- A mention token is syntactically valid, but some recipients have muted, paused, or mention-only notification preferences, so the CLI cannot guarantee who will actually be notified.
- A channel history query or channel message-search query returns no visible matches, too many plausible matches for manual inspection, or only partial visibility because the API key cannot see the full conversation history.
- The user requests a reply or reaction against a message that has been deleted, aged out of the available inspection window, or belongs to a different conversation than expected.
- The user fetches replies for a thread root that exists in channel history but has no visible replies, has inaccessible replies, or is no longer treated upstream as a retrievable thread root.
- A user can inspect a message in channel history or search results but cannot fetch its thread replies, reply to it, add a reaction, or remove a reaction because visibility and mutation permissions differ.
- A message is inspectable, but the upstream response omits reaction details or does not indicate whether the current actor previously added a given reaction, so the CLI must present reaction follow-up as visibility-scoped rather than fully knowable.
- The user attempts to remove a reaction that is already absent, was added by someone else but is not removable by the current actor, or is rejected by upstream because the message state changed after inspection.
- The user attempts to edit a message that is no longer editable because it was deleted, locked by upstream state, changed after inspection, or is no longer attributable to the current actor.
- The user attempts to delete a message that has already been deleted, is no longer visible, or is not deletable with the current permissions or upstream policy.
- Message inspection output is consumed by automation, so a summarized human-readable message reference is insufficient without the explicit message identifier and channel context needed for follow-up actions.
- Message inspection or thread inspection returns visible `files` or `attachments` metadata for some messages but not others, so the CLI must distinguish between “no files were exposed” and “this message definitely has no files.”
- The upstream API returns only partial visibility for channels, DMs, or users, and the CLI must make it clear that results reflect the visible subset rather than the entire workspace.
- The user requests recent messages for a DM, but the grounded upstream API surface documents message listing specifically for channels.
- The user wants a workspace-wide search result, but the grounded first-release scope limits message search to one selected accessible channel at a time so results remain actionable and clearly scoped.
- A thread root is inspectable, but some replies are omitted, hidden, inaccessible, or returned without full metadata, so thread output must remain explicitly visibility-scoped.
- A message exposes a visible `files[].path` URL, but that URL is not directly retrievable with the addon `ApiKey` alone.
- A message exposes visible file metadata and a file `path`, but the local machine does not have a compatible Pumble desktop or web session for the backing file host.
- A previously compatible local Pumble desktop or web session for file access has expired or no longer authorizes the selected file URL.
- A visible file reference points to content the user can see in message metadata but can no longer download because the remote file was removed, permissions changed, or the resolved download URL expired.
- A file was previously attached to a message that has since been deleted, and the backing file is no longer downloadable or discoverable even though the operator previously knew its direct file URL.
- A message exposes visible file or attachment metadata but not a stable downloadable locator or per-file identifier that is sufficient for an unambiguous follow-up download request.
- A message exposes multiple files or attachments, and the user’s download request does not uniquely identify which file to retrieve.
- The user chooses a local download destination that is missing, not writable, or would conflict with an existing file in a way the CLI cannot resolve safely without explicit user intent.
- A multi-user DM send request mixes valid and invalid participant identifiers, mixes emails with canonical user identifiers, resolves to an ambiguous participant set, or produces a participant set different from what the user intended.
- A multi-user DM send request contains duplicate recipients after normalization or includes the caller as a recipient.
- Required local configuration or saved API key is missing, incomplete, or no longer valid at command time.
- No saved credential exists, but a supported environment-variable override is provided for one-off or automation use.
- Both a supported environment-variable override and a saved local credential are present, and the CLI must use the override while making the active source clear without exposing the secret.
- The persisted credential file exists but is not owned by the local user, is readable beyond the documented local-only scope, or otherwise violates the required file-permission constraints.
- Local resolution succeeds, but the downstream Pumble API rejects the action, the workspace forbids it, or the API is unavailable.
- The user requests `--json`, but validation, safety, or permission checks block the command before any remote mutation.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The system MUST operate as a local command-line interface that talks directly to the Pumble-owned upstream surfaces required for in-scope workflows, including the official addon API surface for documented messaging operations and the separately validated session-backed web/file-transfer surface for in-scope file transfer, and MUST NOT require MCP, hosted middleware, or a third-party proxy to complete those workflows.
- **FR-002**: The system MUST allow users to configure and reuse the local Pumble connection and authentication information required for repeated CLI use.
- **FR-003**: The first release MUST support manual authentication bootstrap using a user-generated Pumble API key that the user obtains from Pumble.
- **FR-003a**: The first release MUST support a supported environment-variable credential input mode for non-persistent or automation-oriented use.
- **FR-003b**: The first release MUST support a locally saved credential input mode for repeated interactive use, stored in CLI-owned local configuration storage, and MUST NOT force reusable authentication to be environment-variable-only.
- **FR-003c**: When both the supported environment-variable credential and the saved local credential are present, the environment-variable credential MUST take precedence for that invocation.
- **FR-003d**: When the CLI persists a credential locally, it MUST document and enforce local-only ownership and restricted file-permission constraints for the CLI-owned credential storage before treating the saved credential as usable.
- **FR-003e**: When relevant to setup, validation, or command execution, the system MUST indicate whether the active credential source is the environment override or the saved local configuration without exposing the secret itself.
- **FR-004**: The first release MUST support one saved local Pumble context at a time and MUST NOT require multi-profile or multi-workspace management.
- **FR-005**: The system MUST support sending a direct message either to exactly one resolved user using an official Pumble-supported canonical user identifier, including `email` or `userId`, or to a deliberate multi-user DM using a supported recipient set expressed entirely as `emails` or entirely as `userIds`.
- **FR-006**: The system MUST support sending a message to exactly one existing accessible channel using a documented upstream channel target, including an exact `channel` name, a `channelId`, or one exact resolved lookup result that produces one of those upstream inputs.
- **FR-007**: The system MUST support listing or looking up accessible users for the configured context and MUST return canonical identifiers and enough display metadata to help the user choose the correct person.
- **FR-008**: The system MUST support listing or looking up accessible channels and DMs for the configured context and MUST return canonical conversation identifiers and enough display metadata to help the user choose the correct conversation.
- **FR-009**: The system MUST support listing, inspecting, and querying messages in one selected accessible channel exposed by the configured upstream API surface, including recent-history and search flows, and MUST return explicit message-reference fields sufficient for later reply, reaction, edit/delete, or file-download workflows, including the message identifier and the channel target/context needed to act on that message.
- **FR-009a**: When channel history or search results include visible `files` or `attachments` metadata for a message, the system MUST preserve that visible file metadata in inspection output so users and automation can decide whether file-download follow-up is actionable, including `files` entry details such as file identifier, name, MIME type, `path`, thumbnails, and timestamps when those fields are exposed upstream.
- **FR-010**: The system MUST support fetching replies for an existing channel thread message when the configured upstream API surface and current permissions allow thread inspection, and MUST return the thread root context together with visible reply messages in a form that preserves actionable root and reply message references.
- **FR-010a**: Thread inspection MUST be treated as a first-class workflow and MUST preserve reply ordering, root-to-reply relationships, and visibility-scoped metadata robust enough for downstream follow-up actions against either the root or an individual visible reply.
- **FR-011**: The system MUST support replying to an existing channel message when the configured upstream API surface and current permissions allow replies for that channel.
- **FR-012**: The system MUST support adding a reaction to an existing channel message when the configured upstream API surface and current permissions allow reactions for that message.
- **FR-013**: The system MUST support removing a reaction from an existing channel message when the configured upstream API surface and current permissions allow removal for that message and reaction state.
- **FR-013a**: The system MUST support editing an existing message when the configured upstream API surface and current permissions or message state allow message edit for the referenced message.
- **FR-013b**: The system MUST support deleting an existing message when the configured upstream API surface and current permissions or message state allow message deletion for the referenced message.
- **FR-013c**: The first release MUST support file upload for channel messages, channel-thread replies, and direct messages through the session-backed web transfer flow, even though that flow is not documented on the addon `ApiKey` surface. The specification MUST distinguish the in-tree live-captured channel-message flow from the separately inferred-and-contract-tested thread-reply and direct-message final-send paths rather than conflating them.
- **FR-013d**: The system MUST support downloading a selected visible file or attachment reference from an inspectable message when inspection exposes an unambiguous file object or file `path`, the user has compatible local Pumble desktop or web session access to retrieve that file, and the user provides a valid local destination. The system MUST NOT imply that the addon `ApiKey` alone is sufficient for direct retrieval from the returned file URL.
- **FR-013e**: The system MUST support uploading one local file into channel messages, channel-thread replies, and direct messages using the required upload-token, file-host upload, finalize, and message-send steps for those conversation types, and MUST NOT imply that the addon `ApiKey` alone powers that transfer.
- **FR-014**: The system MUST provide a local alias layer for canonical targets used by the CLI, including user and channel targets, without changing the upstream API contract.
- **FR-015**: The system MUST support shorthand targeting, including first-name-only aliases, only for user aliases and only when the shorthand resolves deterministically to exactly one person from local alias data and locally stored display metadata.
- **FR-016**: The system MUST allow users to create, update, list, and remove local alias entries for user and channel targets.
- **FR-017**: The system MUST interpret a valid canonical identifier before attempting alias-based resolution.
- **FR-018**: Alias and shorthand matching MUST be case-insensitive, MUST ignore surrounding whitespace, and MUST treat post-normalization collisions as ambiguous.
- **FR-019**: The system MUST fail safely when target resolution, conversation resolution, thread-root resolution, or message-reference resolution is ambiguous, missing, inaccessible, or otherwise invalid, and it MUST NOT perform a remote mutation unless resolution produces exactly one valid intended target.
- **FR-020**: The system MUST provide a lookup, preview, dry-run, or equivalent non-mutating path for all confirmed in-scope remote-mutating messaging actions, including one-to-one direct message send, multi-user direct message send, channel message send, reply, reaction add, reaction removal, message edit, and message delete.
- **FR-021**: Preview, lookup, list, history, search, and inspection flows MUST NOT create or mutate remote Pumble messages or reactions.
- **FR-021a**: File download MUST NOT mutate remote Pumble state and MUST be modeled as a retrieval action distinct from preview-only inspection.
- **FR-022**: The system MUST make target and action resolution inspectable by reporting the original input, the resolution source, the final canonical target or message reference when successful, and whether the result is preview-only or a live action.
- **FR-023**: The system MUST support both human-readable output and machine-readable `--json` output for core configuration validation, lookup/list, history/search, inspection, thread-reading, message-maintenance, file-download, and messaging workflows, with human-readable output remaining the default when `--json` is not requested.
- **FR-024**: The system MUST return actionable errors for invalid or missing configuration, invalid persisted-credential ownership or file-permission state, authentication failures, permission failures, ambiguous targets, not-found targets, inaccessible conversations, inaccessible thread roots, invalid message references, unsupported actions, remote API failures, missing or incompatible local file-access session state for download, local destination failures, and blocked-before-mutation validation or safety failures.
- **FR-025**: Core commands MUST return a non-zero exit status when configuration is invalid, target resolution fails, authentication fails, a remote-mutating action fails, or the requested action is blocked before execution.
- **FR-026**: The system MUST keep local alias and configuration data distinct from remote Pumble data and MUST NOT imply that aliases are stored in or synchronized by Pumble.
- **FR-027**: Commands that mutate remote state MUST preserve enough command feedback for a user to understand which final canonical conversation or message was or would be acted upon.
- **FR-028**: Message inspection output MUST include enough stable metadata for a user to identify the intended message for reply, reaction add/remove, or thread follow-up, including explicit message-reference fields, author context, and message timing context.
- **FR-028a**: When the upstream API includes reaction data on inspected channel or thread messages, history, search, and thread-reading output MUST preserve that visible reaction summary and MUST include actor-specific reaction state when the upstream response exposes it.
- **FR-028b**: When the upstream API includes visible file or attachment metadata on inspected channel or thread messages, history, search, and thread-reading output MUST preserve enough of that metadata for the user to distinguish candidate files and, when the upstream response exposes one, identify the retrievable file reference or download locator unambiguously rather than assuming that such a locator is always present, including `files` entry details such as file identifier, name, MIME type, `path`, thumbnails, and timestamps when available.
- **FR-029**: When thread replies are fetched, the output MUST preserve the relationship between the thread root and each visible reply so users and automation can act on the correct message in context.
- **FR-030**: When the upstream API exposes only the subset of users, channels, DMs, threads, or messages visible to the configured key, the system MUST present results as visibility-scoped rather than implying full-workspace completeness.
- **FR-031**: If group DMs are returned by upstream conversation-listing data or created by an in-scope send flow, the system MUST identify them distinctly from 1:1 DMs and channels in output.
- **FR-032**: The initial feature scope MUST focus on safe messaging and message-follow-up workflows, including scoped single-message edit/delete plus validated session-backed file download and upload actions, rather than workspace-administration, bulk destructive maintenance, or broader content-management workflows.
- **FR-033**: A single multi-user DM send request MUST use one homogeneous recipient identifier set and MUST reject mixed identifier types before any remote mutation.
- **FR-034**: For a multi-user DM send request, the system MUST reject duplicate recipients after normalization rather than silently deduplicating them.
- **FR-035**: For a multi-user DM send request, the system MUST reject self-recipient entries rather than silently removing or normalizing them away.
- **FR-036**: The system MUST NOT require users or automation to rely on a single opaque message-reference token when explicit message-reference fields are available from inspection or list output.
- **FR-037**: When `--json` is requested, the system MUST emit structured output for both successful and unsuccessful outcomes, including failures detected before any remote mutation occurs.
- **FR-038**: The system MUST support user-authored inline mention content in every in-scope message-composition action, including one-to-one direct-message send, multi-user direct-message send, channel-message send, and reply bodies.
- **FR-039**: The first release MUST treat documented Pumble workspace-member mentions, special channel mentions `@channel` and `@here`, user-group mentions, and channel links as in-scope message content for composed-message actions.
- **FR-040**: The system MUST preserve authored mention and channel-link text in preview and live send/reply flows and MUST keep recipient or conversation target resolution separate from inline message-body content.
- **FR-041**: The system MUST NOT require or perform local alias or shorthand expansion inside message bodies; the alias layer applies only to CLI target resolution, not to message-body transformation.
- **FR-042**: For mention classes whose effect depends on plan tier, conversation type, workspace permissions, channel settings, or recipient notification settings, the system MUST treat notification behavior as upstream-controlled and MUST NOT guarantee that a typed token will notify recipients rather than render as plain text.
- **FR-043**: The system MUST NOT reject an otherwise valid in-scope message solely because its body contains `@channel`, `@here`, a user-group mention, or a channel link token that upstream may later treat as plain text, unless the underlying messaging action itself is unsupported or rejected.
- **FR-044**: The first release MUST support mention composition without requiring CLI-managed inline mention autocomplete, mention-specific lookup, pre-send inline mention or channel-link entity validation/canonicalization, mention permission introspection, or UI-style warning flows for `@channel` or `@here`.
- **FR-045**: The system MUST scope `@channel` and `@here` notification semantics to channel composition contexts, including replies to channel messages where upstream supports those mentions, and MUST NOT imply equivalent channel-wide notification behavior for direct messages.
- **FR-046**: The first release MUST scope message-history queries, channel message search, and thread-reply fetching to channel-thread contexts exposed by documented upstream endpoints and MUST NOT imply generic DM history, DM search, or DM thread inspection.
- **FR-047**: Channel history, search, and thread-reading flows MUST preserve enough context in each result for the user to continue with reply or reaction add/remove actions without re-identifying the conversation from scratch.
- **FR-048**: Edit and delete workflows MUST operate on one explicitly resolved message reference at a time and MUST NOT imply bulk edit/delete support.
- **FR-048a**: When deleting a message that contains uploaded files, the system MUST treat any later file-download outcome as upstream-controlled and MUST NOT promise post-delete file retention, post-delete direct-file accessibility, or continued file discoverability.
- **FR-049**: File-upload workflows MUST validate local file inputs before any remote mutation and MUST fail safely when the input path, readability, or file-selection state is invalid.
- **FR-050**: File-download workflows MUST require an unambiguous visible file reference, compatible local Pumble session access for the backing file host, and a valid writable local destination before transfer begins.
- **FR-051**: The first release MUST describe file-download and file-upload scope separately and explicitly identify their auth surface: file download is in scope when inspected message metadata exposes a usable file reference or `path` and compatible local session access exists, while file upload is in scope for channel messages, channel-thread replies, and direct messages when a compatible local session can execute the validated upload-token, file-host upload, finalize, and message-send path for that target.
- **FR-051a**: The specification and public technical docs MUST distinguish between file-transfer behaviors validated by in-tree live captures and file-transfer behaviors validated during exploration or implementation without an in-tree live capture, and MUST NOT overstate the provenance of download validation.
- **FR-052**: For session-backed file transfer, the system MUST prefer the Pumble desktop app's locally persisted session state when available and MAY fall back to compatible browser session storage when the desktop app store is unavailable.
- **FR-053**: Session-backed file-transfer workflows MUST report which local session source is active when relevant for diagnosis, without exposing token values.

### Key Entities *(include if feature involves data)*

- **CLI Profile**: The local saved context a user relies on to run commands repeatedly, including the connection details and, when the user chooses persistence, the locally saved credential held in CLI-owned configuration storage for the CLI.
- **Credential Source**: The active API-key authentication source for a command invocation, either a supported environment-variable override or the saved local credential in CLI-owned configuration storage. The source may be reported to the user, but the secret value itself is never shown.
- **Session Source**: The local session store used for session-backed file transfer, with the Pumble desktop app's locally persisted session state preferred when available and compatible browser session storage used as fallback when the desktop app store is unavailable. This is distinct from the API-key credential source and may be reported diagnostically without exposing token values.
- **Canonical User Target**: An official Pumble user identifier, represented by `email`, `userId`, or equivalent upstream user identity returned by lookup flows.
- **Canonical Conversation Target**: An upstream Pumble conversation reference for a channel or DM that the CLI can inspect or act on; for channels, the documented API accepts an exact channel name or `channelId` as a direct target input.
- **Alias Entry**: A local mapping from a human-friendly alias to a canonical user or channel target, optionally enriched with display information that helps explain resolution results and support user shorthand matching.
- **Resolution Result**: The user-visible outcome of processing a target or message input, including the original input, resolution method, final canonical identifier when successful, or ambiguity/not-found details when unsuccessful.
- **Composed Message Body**: The user-authored text sent in a direct message, channel message, or reply. It is distinct from CLI target arguments and may include documented Pumble mention or channel-link syntax.
- **Message Reference**: The explicit canonical message identifier plus the channel target/context and related metadata needed to identify one specific upstream message for inspection, thread reading, reply, or reaction add/remove. This is exposed as structured data for machine-readable output rather than only as one opaque combined token.
- **Visible Reaction Summary**: The inspected reaction metadata, when returned by the upstream API for a message, that helps a user or automation understand which emoji are currently present and, where available, whether the configured actor has already applied them.
- **Thread View**: The user-visible inspection result for one selected channel thread root, including the root message reference, reply ordering as exposed upstream, and the visible reply message references needed for further follow-up.
- **File Reference**: The visible file or attachment metadata associated with an inspectable message or thread reply that lets the user identify one candidate file and its relationship to the containing message and, when the upstream payload exposes enough information, one unambiguous downloadable reference or locator for follow-up retrieval. This may include upstream `files` fields such as file identifier, name, MIME type, `path`, thumbnails, and timestamps, and retrieval may depend on a compatible local Pumble desktop or web session rather than on the addon `ApiKey` alone.
- **Local File Input**: A user-supplied local filesystem path selected for upload, together with the locally knowable properties needed for validation before any remote transfer attempt.
- **Mention Token**: A user-authored inline token that Pumble may interpret as a workspace-member mention, special channel mention, user-group mention, or channel link depending on conversation context, permissions, plan support, and recipient settings.
- **Message Action Request**: The user’s intent to send, reply, add a reaction, remove a reaction, edit a message, delete a message, download a file, or upload a file in Pumble, optionally in preview mode instead of live mutation mode where preview is applicable.

### Assumptions

- The feature is grounded in the documented Pumble API addon surface for sending one-to-one and multi-user direct messages, posting and replying in channels by exact channel name or `channelId`, adding and removing reactions, listing or searching messages in a channel, fetching replies for a channel thread message, listing channels and DMs available to the configured user, and listing users.
- The current grounded addon API documentation also exposes single-message edit and single-message delete workflows for referenced messages.
- The configured API key acts with the permissions and visibility of the user who created it and therefore may not expose the full workspace.
- The first release uses a user-generated Pumble API key as its authentication credential.
- The same API key may be supplied through a supported environment-variable override for non-persistent use or through CLI-owned local configuration storage for repeated interactive use.
- Persisted credential storage is local to the invoking user, with documented ownership and file-permission constraints; the first release does not depend on OS keychain or external secret-store integration.
- Name-based convenience targeting depends on locally managed alias and display metadata rather than automatic full-workspace name search.
- Mention behavior is grounded in documented Pumble message syntax, but whether a token actually triggers notifications depends on workspace permissions, plan support, channel settings, conversation type, and recipient notification settings.
- Inline mention and channel-link rendering is finalized by Pumble at send/render time, so the CLI does not rely on full local knowledge of upstream members, groups, or channels to accept authored mention-like body text.
- The first feature is planned around exactly one active local Pumble context, and multi-profile behavior is out of scope.
- Official Pumble product documentation supports attaching files in channels, threads, and direct messages, and supports downloading files from conversations.
- Real inspected addon API message payloads already expose file metadata through `files` entries, including identifiers, names, MIME types, file paths, thumbnails, and timestamps, and a real uploaded PDF was visible through `listMessages` in channel `bot`.
- Direct retrieval from the returned `files[].path` URL is not authorized by the addon `ApiKey` alone.
- File download becomes actionable when the local machine also has a compatible authenticated Pumble desktop or web session for the backing file host; that session-backed access pattern was validated during implementation/probing against a real file URL, but the current repo does not yet carry a matching live download capture in-tree.
- File upload is actionable through a validated session-backed web flow that obtains an upload token, uploads bytes to the backing file host, finalizes the uploaded file, and then attaches that file in the message-send flow.
- The Pumble desktop app's local storage has been validated to contain the live session tokens required for the session-backed file-transfer workflow and is the preferred local session source; compatible browser storage can act as fallback when needed.
- A validated delete test against a real uploaded-file message showed that deleting the parent message removed the message itself and later caused the file URL to return `404`, so the specification does not assume that uploaded files remain reachable after message deletion.
- The official addon/API key surface still does not document dedicated file-upload endpoints, so the spec distinguishes documented addon capabilities from separately validated session-backed web capabilities rather than assuming they are the same surface.
- The intended production implementation language for the CLI is Go; existing Python scripts are treated as prototype and validation tooling rather than the long-term delivered runtime.
- Multi-user DM sending is supported through the documented `dmGroup` flow, but the first release does not assume additional DM-lifecycle or participant-management operations beyond the send flow itself.
- Special mentions such as `@channel` and `@here` are relevant to channel replies as well as top-level channel messages because Pumble documents their notification behavior for message threads, but the CLI does not guarantee recipient notification outcomes.
- Channel history, search, and thread-reply inspection are intentionally scoped to one selected accessible channel or thread root at a time so that returned results remain clearly actionable and aligned with the documented upstream message endpoints.
- Reaction-removal usability depends on whatever reaction metadata the upstream inspection endpoints expose for messages; the CLI preserves that visible reaction state when available but does not assume it can infer hidden or omitted actor-specific reaction details.

### Explicitly Out of Scope

- **Broader DM lifecycle management**: Participant-management, DM-administration, or other follow-on DM lifecycle actions beyond sending a deliberate multi-user DM are deferred to keep the first release focused.
- **Channel lifecycle and membership management**: Even though upstream documentation also covers channel creation, creating channels, archiving or unarchiving channels, inviting members, and other administrative conversation-management actions are deferred because this feature focuses on messaging workflows.
- **Bulk or policy-heavy content maintenance**: Bulk edit/delete, scheduled deletion, undo/restore, message-retention administration, moderation tooling, and other high-scope content-governance workflows are deferred to keep the first release focused on one-message-at-a-time follow-up actions.
- **Generic DM message inspection and DM follow-up discovery**: Because the grounded upstream documentation describes message-history and follow-up discovery endpoints specifically for channel contexts, the first release does not promise recent-message inspection for DMs, DM message search, or DM reply/reaction workflows that depend on CLI-discovered DM message history.
- **Workspace-wide cross-conversation message search**: The first release keeps search actionable by scoping message-history and search queries to one selected accessible channel at a time rather than promising a global workspace search surface.
- **Thread-side notification management and channel cross-post side effects**: Following or unfollowing threads, retroactive “also send to channel” behavior, and other thread-notification-management flows from the product UI are out of scope unless separately grounded for the CLI surface.
- **Broader file-management workflows**: Recent-files browsing, cloud-provider pickers, copying file links, forwarding existing files to another conversation, batch zip downloads, preview rendering, and standalone file-browser/history views are out of scope for the first release.
- **Additional file-upload target expansion beyond the v1 matrix**: Session-backed file-upload support beyond channel messages, channel-thread replies, and direct messages is out of scope for this specification state unless those additional paths are explicitly validated later.
- **CLI-managed mention authoring assistance**: Inline mention autocomplete, mention-specific lookup, alias-to-mention expansion, automatic rewriting of friendly names into canonical mention tokens, pre-send validation of exactly who a mention will notify, and pre-send verification that inline mention or channel-link tokens map to visible upstream entities are deferred.
- **UI-specific mention warnings and side-effect flows**: Reproducing product warning dialogs for `@channel` or `@here` in larger channels, or supporting UI-side effects such as invite prompts that can appear after mentioning a non-member in a channel, is out of scope for the CLI.
- **Broader workspace administration and profile management**: User administration, workspace settings, notification preferences, and remote profile-editing actions are out of scope for this feature.
- **Shared alias synchronization and multi-profile support**: Alias sharing across machines or teammates, and multiple saved workspaces or profiles, are deferred to keep the first release simple and locally owned.
- **OS keychain or external secret-store integration**: Native OS keychain storage and third-party secret-store integrations are deferred because the first release is satisfied by environment-variable override support plus CLI-owned local configuration storage with local-only permission constraints.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In acceptance testing, 100% of successful one-to-one direct-message, multi-user direct-message, and channel-message commands in scope resolve to exactly one intended user, participant set, or channel before sending.
- **SC-002**: In acceptance testing, 100% of preview or dry-run operations for send, reply, reaction-add, and reaction-removal workflows return the intended target or message reference without creating a remote Pumble mutation.
- **SC-002a**: In acceptance testing, 100% of preview or dry-run operations for message edit and message delete workflows return the intended target or message reference without creating a remote Pumble mutation.
- **SC-003**: After completing one-time local setup, a user can discover a canonical user, participant set, or conversation target from the terminal and complete an in-scope send action without re-entering saved authentication details, while still being able to override the saved credential for a later invocation through the supported environment-variable path.
- **SC-004**: In acceptance testing, 100% of successful reply, reaction-add, and reaction-removal workflows identify the acted-on channel message in command output using the explicit message identifier and channel context needed to repeat or verify the action.
- **SC-004a**: In acceptance testing, 100% of successful message-edit and message-delete workflows identify the acted-on message in command output using the explicit message identifier and channel context needed to verify the change.
- **SC-005**: In acceptance testing, 100% of ambiguous, stale, inaccessible, or not-found targets and message references fail before mutation and return actionable resolution errors.
- **SC-006**: For all in-scope lookup, history/search, thread-reading, send, reply, and reaction add/remove flows, machine-readable output is available for both successful and unsuccessful outcomes and preserves the canonical identifiers and failure details needed to chain or diagnose subsequent CLI actions.
- **SC-006a**: For all in-scope thread-inspection, message-edit/delete, and file-download flows, machine-readable output is available for both successful and unsuccessful outcomes and preserves the canonical message or file identifiers and failure details needed to chain or diagnose subsequent CLI actions.
- **SC-007**: In acceptance testing, 100% of multi-user DM requests that mix recipient identifier types, contain duplicate recipients after normalization, or include the caller as a recipient fail before mutation with explicit validation errors.
- **SC-008**: In acceptance testing, 100% of in-scope message-composition actions—one-to-one direct messages, multi-user direct messages, channel messages, and channel replies—accept and preserve authored mention or channel-link tokens in preview and live output without silently removing or rewriting them.
- **SC-009**: In acceptance testing, 100% of messages whose bodies contain text that resembles a saved alias or shorthand preserve that body text exactly; alias resolution affects only explicit target inputs and never silently expands inline message content into mentions.
- **SC-010**: In acceptance testing, 100% of successful channel-history queries, channel-search queries, and thread-reply fetches return results that remain tied to one selected channel or thread root and expose actionable message references for subsequent reply or reaction add/remove commands.
- **SC-010a**: In acceptance testing, 100% of successful thread-inspection commands return the thread root plus ordered visible replies, preserve the root-to-reply relationship, and expose actionable message references for follow-up actions against either the root or a visible reply.
- **SC-011**: In acceptance testing, 100% of mention-related cases that are limited by permissions, plan support, or conversation context either proceed with preserved authored text or fail only because the underlying upstream messaging action is unavailable, not because the CLI over-constrains mention syntax on its own.
- **SC-012**: In acceptance testing, 100% of invocations where both the supported environment-variable credential and the saved local credential are present use the environment-variable source for that invocation and identify the active source without exposing the secret value.
- **SC-013**: In acceptance testing, 100% of attempts to use a persisted credential whose storage violates the documented local-only ownership or file-permission constraints fail before any remote API call and return an actionable local-storage error.
- **SC-014**: In acceptance testing, 100% of successful file-download workflows where inspected message metadata exposes the selected file reference or `path` and a compatible local Pumble desktop or web session is available retrieve exactly the intended file to the requested destination and identify the source message or file reference in command output.
- **SC-015**: In acceptance testing, 100% of file-download attempts with an ambiguous file selection, missing retrievable file reference or `path`, missing or expired compatible local Pumble session access, inaccessible file reference, unsupported upstream transfer path, or invalid local destination fail without implying that a download completed.
- **SC-016**: In acceptance testing, 100% of successful in-scope file-upload workflows for channel messages, channel-thread replies, and direct messages with one valid local file and a compatible local Pumble desktop or web session complete the upload-token, file-host upload, finalize, and message-send sequence and produce exactly one sent message containing the intended uploaded file.
- **SC-017**: In acceptance testing, 100% of file-upload attempts with an invalid local file input, missing or expired compatible local session state, failed upload-token acquisition, failed file-host upload, or failed finalize/send stage fail with stage-specific actionable errors and do not imply that the full workflow completed.
- **SC-018**: In acceptance testing, when a successfully deleted message previously contained uploaded files, command output never implies that those files remain downloadable, directly retrievable, or discoverable after deletion unless a fresh post-delete check confirms that state explicitly.


## Clarifications

### Session 2026-04-18

- Q: Are alias and name-based targeting features part of the remote Pumble data model? -> A: No. Alias and name-based targeting in this feature are local CLI conveniences only. Calls to the official Pumble API still rely on canonical upstream identifiers and upstream lookupable data.
- Q: Which authentication bootstrap methods are in scope for the first release? -> A: The first release supports manual setup with a user-generated Pumble API key used through supported local CLI credential inputs. Browser login, OAuth-style flows, and automatic installation of the Pumble API addon are out of scope.
- Q: How is the saved Pumble API key sourced and stored in the first release? -> A: The first release supports two credential input modes: a supported environment-variable override for non-persistent or automation use, and a locally saved credential in CLI-owned config storage for repeated interactive use. Persisted credentials require documented local-only ownership and restricted file-permission semantics. OS keychain or secret-store integration is not required in the first release, and the CLI makes the active credential source clear when relevant without exposing the secret itself.
- Q: Should the first release support multiple saved Pumble workspaces or profiles? -> A: No. The first release supports one saved local Pumble context at a time.
- Q: What data can shorthand such as first-name-only matching use? -> A: Shorthand resolution uses only the user’s local alias catalog and locally stored display metadata. The first release does not search the full workspace member list by name.
- Q: If an input looks like both a local alias and a canonical identifier, which interpretation wins? -> A: Canonical identifier interpretation wins. Alias resolution is attempted only when the input is not already a valid direct identifier.
- Q: How are alias and shorthand inputs normalized? -> A: Matching is case-insensitive and ignores surrounding whitespace. Any collision after normalization is treated as ambiguous and blocks sending.
- Q: Is this feature still limited to one-recipient direct messaging? -> A: No. The feature now covers the broader documented messaging surface needed for a practical local CLI: one-to-one direct messaging, multi-user direct messaging, channel messaging, lookup/list flows, channel-message inspection, thread inspection, replies, reactions, single-message edit/delete, file transfer, configuration, and local resolution conveniences.
- Q: Should aliases dominate product scope now that the CLI is broader? -> A: No. Alias and shorthand remain optional accelerators layered on top of canonical user, channel, and conversation discovery workflows.
- Q: Are multi-recipient/group-DM authoring flows required in the first release? -> A: Yes. The first release supports sending a multi-user DM using the documented upstream `dmGroup` flow with a deliberate recipient set provided as `userIds` or `emails`.
- Q: Which conversations support recent-message inspection in the first release? -> A: Recent-message inspection is grounded for channels because upstream `listMessages` is documented specifically for channel messages. The first release does not assume generic DM message listing.
- Q: How broad are channel history and message-search flows in the first release? -> A: The first release supports history and search queries within one selected accessible channel at a time so results stay tied to actionable channel message references; it does not promise generic DM history or workspace-wide search across all conversations.
- Q: Does thread support in the first release include reading existing replies or only posting a reply? -> A: It includes fetching replies for a selected channel thread message so users can inspect existing thread context before acting.
- Q: How does channel targeting work for sends and replies in the first release? -> A: Channel posting and reply flows may target an exact upstream channel name directly or a `channelId`, because both are first-class inputs in the documented API.
- Q: Is reaction removal part of the first release or only reaction add? -> A: Reaction removal is in scope as the symmetric follow-up action for an existing reacted message reference when upstream permissions and state allow it.
- Q: Must channel history, search, and thread-inspection output expose reaction state needed for reaction follow-up? -> A: Yes. When upstream returns reaction data for inspected messages, the CLI includes a visible reaction summary and, where available, whether the current actor has applied a reaction, so reaction add/remove follow-up does not depend entirely on out-of-band context.
- Q: Are destructive or workspace-administration operations part of this feature? -> A: The feature still excludes workspace-administration flows such as channel creation and membership management, but it now includes scoped message maintenance and file-transfer workflows that are part of day-to-day messaging: single-message edit, single-message delete, implemented session-backed file download, and validated session-backed file upload for channel messages, channel-thread replies, and direct messages.
- Q: How is machine-readable output exposed for automation in the first release? -> A: Core configuration validation, lookup, inspection, thread-reading, message-maintenance, file-transfer, and messaging commands expose machine-readable output through a stable `--json` flag, while human-readable output remains the default.
- Q: What message reference contract should inspectable message output expose? -> A: The CLI exposes message references as explicit fields rather than a single opaque token. Inspection and follow-up-capable outputs include the message identifier plus the channel context needed for later reply, thread inspection, reaction add/remove, message edit/delete, or file-download follow-up; human-readable output may summarize this, while `--json` returns the structured fields directly.
- Q: What recipient validation rules apply to multi-user DM sends in the first release? -> A: A single group-DM send must use one homogeneous identifier set, either canonical user identifiers or emails, but not both together. Duplicate recipients after normalization and self-recipient entries are rejected before sending for safety and predictability.
- Q: How should `--json` behave for unsuccessful outcomes? -> A: When `--json` is requested, the CLI emits structured output for both successful and unsuccessful outcomes, including validation or safety failures that block execution before any remote mutation. Human-readable output remains the default when `--json` is not requested.
- Q: Across which actions must mention support apply in the first release? -> A: Mention support applies wherever the CLI composes message text in scope for this feature: one-to-one direct messages, multi-user direct messages, channel messages, and replies to channel messages.
- Q: Which mention classes are in scope for the first release? -> A: The first release treats documented Pumble workspace-member mentions such as `@AnnMorrison`, special channel mentions `@channel` and `@here`, user-group mentions such as `@marketing_team`, and channel links such as `#marketing_team` as in-scope message content.
- Q: Does the local alias layer expand into inline mentions inside message bodies? -> A: No. Local aliases and shorthand resolve CLI command targets only. The first release does not rewrite message-body text into Pumble mentions or channel links.
- Q: How should mention permissions or plan limitations affect CLI behavior? -> A: Mention outcomes remain upstream-controlled. If Pumble permissions, plan limits, channel settings, or conversation context prevent a typed token from acting as a mention, the CLI still preserves the authored text and does not promise notification behavior it cannot establish locally.
- Q: Must the CLI locally validate or canonicalize inline mention or channel-link tokens before sending? -> A: No. Inline `@member`, `@group`, `@channel`, `@here`, and `#channel`-style text is treated as authored message content. The CLI preserves it as typed and does not require pre-send local existence checks, mention parsing, or canonicalization for those inline tokens.
- Q: Are message edit and message delete workflows in scope for the first release? -> A: Yes. Single-message edit and single-message delete are now first-class follow-up workflows when the referenced message is resolvable and upstream permissions or message state allow the action.
- Q: What should the specification assume about deleting a message that has uploaded files attached? -> A: The specification assumes message deletion operates at the message level and may also make attached uploaded files non-retrievable through normal file access paths. The CLI must therefore not imply that uploaded files will remain downloadable or discoverable after the parent message is deleted.
- Q: Are file upload and file download workflows in scope even though the addon API surface search did not clearly expose dedicated upload/download endpoints? -> A: Yes. File upload and file download are in product scope for the CLI because official Pumble user-facing documentation supports attaching and downloading files in channels, threads, and direct messages. The addon/API key surface still does not clearly document dedicated upload/download endpoints. Upload is grounded by the validated session-backed channel-message web flow with in-tree live captures, while thread-reply and direct-message final-send shapes remain inferred behind explicit adapters and tests. Download is implemented against the same session-backed auth model and was validated during exploration without a matching in-tree live capture yet.
- Q: What exactly remains unresolved about file transfer after adding upload/download scope? -> A: The unresolved point is now the documented addon/API contract, not whether file transfer is possible at all. The first release explicitly includes session-backed file upload for channel messages, channel-thread replies, and direct messages, while still distinguishing those validated session-backed flows from the separately documented addon `ApiKey` surface.
- Q: How explicit should thread inspection be in the first release? -> A: Thread inspection is a first-class workflow, not merely an implementation detail of replies. The CLI must let the user inspect a selected thread root and its visible replies with ordered results, root/reply relationships, and actionable message references robust enough for downstream follow-up actions.
- Q: What is now confirmed about file metadata in inspected message payloads? -> A: Inspected addon API message payloads can expose real file metadata through `files` entries, including identifiers, names, MIME types, file paths, thumbnails, and timestamps, and a real uploaded PDF in channel `bot` was already visible through `listMessages`.
- Q: What authentication split defines confirmed file-download scope? -> A: File download is in scope when inspected message metadata exposes a file object or `path` URL and the user also has a compatible local Pumble desktop or web session that can access the backing file host. The addon `ApiKey` alone is not sufficient for direct retrieval from the returned `files[].path` URL.
- Q: How should the specification treat file upload after validating the web-session flow? -> A: File upload is now confirmed for the first release through Pumble's session-backed web flow, even though it is still not documented on the official addon `ApiKey` surface. The spec distinguishes the live-captured channel-message upload path from the thread-reply and direct-message final-send paths that remain inferred behind dedicated adapters and contract tests, and treats all three as in scope when the local machine has a compatible authenticated Pumble desktop or web session that can obtain upload tokens and complete the backing file-host transfer.
- Q: What local auth source should the CLI treat as primary for session-backed file transfer? -> A: The CLI treats the Pumble desktop app's local session storage as the primary source for session-backed file transfer because it has been validated to contain the required live session tokens. Compatible browser storage may be used as a fallback when the desktop app store is unavailable.
- Q: What implementation language should the real CLI target for the first release? -> A: The real CLI targets Go as its implementation language because single-binary distribution, long-term maintainability, and stable CLI ergonomics matter more than keeping the production implementation in the faster-moving prototype language. Existing Python scripts may remain as validation or reverse-engineering utilities, but they are not the intended product stack.
