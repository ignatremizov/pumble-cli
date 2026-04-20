# Tasks: Local Pumble API CLI

**Input**: Design artifacts from `/specs/001-local-pumble-cli/`
**Prerequisites**: `plan.md`, `spec.md`, `research.md`, `data-model.md`, `quickstart.md`, `contracts/`

## Tasking notes

- Linux-first session discovery is intentional for v1; keep platform-specific work scoped to Linux paths in `internal/platform/paths/` and `internal/adapters/sessionstore/`.
- Production implementation is Go; Python files under `scripts/` remain prototype/validation tooling only and must not become runtime dependencies.
- Keep v1 scope constrained to safe messaging, scoped follow-up actions, and the validated file-transfer matrix; do not expand into workspace-administration, bulk maintenance, or broader content-management features during implementation. (FR-032)
- File upload must remain decomposed into distinct final-send flows for channel messages, channel-thread replies, and direct messages.
- Desktop-app session storage is the primary source for session-backed file transfer; browser storage is fallback only.
- Add tests only where the spec already requires behavior verification or contract coverage.

## MVP path

1. Complete Setup
2. Complete Foundation
3. Deliver US4 lookup and discovery foundations
4. Deliver US1 direct-message flows
5. Deliver US2 channel-send flow
6. Deliver US4 channel inspection foundations
7. Validate shared preview/JSON contracts before P2 follow-up work

## Setup

- [x] T001 Initialize the Go module, toolchain, and Cobra entrypoint in `go.mod`, `go.sum`, `cmd/pumble-cli/main.go`, and `internal/cli/root.go` (FR-001, FR-023)
- [x] T002 Create the planned package skeleton and placeholder package docs in `internal/cli/`, `internal/core/`, `internal/adapters/`, `internal/platform/paths/`, and `test/` to match `specs/001-local-pumble-cli/plan.md` (FR-001)
- [x] T003 [P] Add shared developer commands and test entrypoints in `Makefile` and `README.md` for `go build` and `go test` workflows described by `specs/001-local-pumble-cli/quickstart.md` (FR-001, SC-003)
- [x] T054 Update `AGENTS.md`, `README.md`, and any setup-facing package docs/comments to reflect the initialized Go project structure, local-first scope, and worker handoff expectations after Setup lands (Maintainability, reviewability)

## Foundation

- [x] T004 Implement XDG-aware config path resolution with Linux-first session-store path helpers in `internal/platform/paths/config.go` and `internal/platform/paths/linux_session_paths.go` (FR-004, FR-052)
- [x] T005 Implement profile and alias persistence models with permission enforcement in `internal/core/auth/profile.go`, `internal/core/alias/model.go`, and `internal/adapters/configstore/store.go` (FR-002, FR-003b, FR-003d, FR-014, FR-026)
- [x] T006 Implement credential selection and safe source diagnostics in `internal/core/auth/credentials.go` and `internal/adapters/configstore/credentials.go` (FR-003a, FR-003c, FR-003e, SC-012, SC-013)
- [x] T007 [P] Implement the shared JSON envelope, human renderer interfaces, and stable error taxonomy in `internal/core/output/envelope.go`, `internal/core/output/render.go`, and `internal/core/errors/errors.go` (FR-023, FR-024, FR-025, FR-037)
- [x] T008 Implement canonical target parsing and resolution result types in `internal/core/targeting/types.go` and `internal/core/targeting/parser.go` (FR-017, FR-019, FR-022, FR-036)
- [x] T009 Implement alias normalization, shorthand resolution, and ambiguity detection in `internal/core/alias/service.go` and `internal/core/alias/normalize.go` (FR-015, FR-016, FR-018)
- [x] T010 Implement shared message, thread, reaction, and file reference models in `internal/core/messaging/types.go`, `internal/core/threads/types.go`, `internal/core/reactions/types.go`, and `internal/core/files/types.go` (FR-009, FR-010a, FR-028, FR-028a, FR-028b)
- [x] T011 Implement the addon API client interface, auth wiring, and reusable request helpers in `internal/adapters/addonapi/client.go` and `internal/adapters/addonapi/http.go` (FR-001, FR-024)
- [x] T012 Implement CLI root wiring for shared flags, preview handling, JSON mode, and exit-code propagation in `internal/cli/root.go` and `internal/cli/common.go` (FR-020, FR-021, FR-023, FR-025)
- [x] T013 Add foundational unit and contract coverage for config permissions, credential precedence, alias normalization, resolution parsing, and output envelopes in `internal/core/auth/auth_test.go`, `internal/core/alias/service_test.go`, `internal/core/targeting/parser_test.go`, `internal/core/output/envelope_test.go`, and `test/fixtures/config/` (SC-003, SC-012, SC-013)
- [x] T065 Capture and curate grounded live endpoint fixtures for the validated addon API and session-backed file-transfer surfaces in `test/fixtures/addonapi/`, `test/fixtures/sessionapi/`, and implementation notes under `specs/001-local-pumble-cli/` so adapter contract tests have stable grounded payloads before deeper feature work proceeds. The in-tree live grounding covers the documented addon lookup/message endpoints exercised during implementation plus the channel-message upload/session stages; thread-reply/direct-message upload final sends remain inferred and file download still has no redacted live capture in-tree. (Implementation readiness, maintainability)
- [x] T055 Update `AGENTS.md`, technical planning docs, and exported code/package comments for the foundation layer so credential/session concepts, adapter boundaries, and shared output/error contracts are clear to narrow workers and reviewers (Maintainability, reviewability)

## User Story 4 - Discover users, channels or DMs, and inspect channel history (Priority: P2)

**Goal**: Establish canonical discovery and actionable channel message inspection that other story phases build on.

**Independent test criteria**: With a valid API key, the CLI can list or look up users and conversations, fetch channel history or search results for one selected channel, and return explicit message references, visible reaction metadata, and visible file metadata in both human-readable and `--json` output.

- [x] T014 [US4] Implement user list and lookup use cases in `internal/core/discovery/users.go` and `internal/adapters/addonapi/users.go` (FR-007, FR-030)
- [x] T015 [P] [US4] Implement conversation list and lookup use cases for channels, DMs, and DM groups in `internal/core/discovery/conversations.go` and `internal/adapters/addonapi/conversations.go` (FR-008, FR-031)
- [x] T016 [US4] Implement channel message history and scoped search use cases in `internal/core/messaging/history.go`, `internal/core/messaging/search.go`, and `internal/adapters/addonapi/messages.go` (FR-009, FR-046, FR-047)
- [x] T017 [US4] Implement message inspection shaping for explicit message references, visible reactions, and visible files in `internal/core/messaging/inspect.go` and `internal/core/files/inspect.go` (FR-009a, FR-028, FR-028a, FR-028b, FR-036)
- [x] T018 [US4] Add discovery and inspection CLI commands in `internal/cli/user_cmd.go`, `internal/cli/conversation_cmd.go`, and `internal/cli/message_cmd.go` (FR-007, FR-008, FR-009, FR-023)
- [x] T019 [US4] Add unit and `httptest` contract coverage for user lookup, conversation lookup, channel history, channel search, and JSON inspection output in `internal/core/discovery/discovery_test.go`, `internal/core/messaging/history_test.go`, `test/integration/addonapi_discovery_test.go`, and `test/fixtures/addonapi/` (SC-006, SC-010)
- [x] T056 [US4] Update `AGENTS.md`, technical docs, CLI help/examples, and exported comments to document discovery semantics, visibility-scoped results, and explicit message/file reference shaping after US4 lands (Maintainability, reviewability)

## User Story 1 - Send a direct message to one known user or a deliberate DM group (Priority: P1)

**Goal**: Send one-to-one and multi-user direct messages with deterministic target resolution and safe preview behavior.

**Independent test criteria**: The CLI can preview and send a one-to-one DM to exactly one resolved user and preview and send a multi-user DM with a homogeneous recipient set while rejecting mixed identifiers, duplicates, self-recipient entries, and ambiguous targets before mutation.

- [x] T020 [US1] Implement direct-message target resolution and one-to-one send use case in `internal/core/messaging/send_dm.go` and `internal/adapters/addonapi/dm.go` (FR-005, FR-019, FR-020, FR-022)
- [x] T021 [US1] Implement multi-user DM validation and send flow in `internal/core/messaging/send_dm_group.go` and `internal/adapters/addonapi/dm_group.go` (FR-005, FR-033, FR-034, FR-035, SC-007)
- [x] T022 [US1] Implement DM CLI commands with preview/live and `--json` behavior in `internal/cli/message_cmd.go` (FR-020, FR-021, FR-023, FR-037)
- [x] T023 [US1] Add unit and contract coverage for DM resolution, homogeneous-recipient validation, preview mode, and structured failures in `internal/core/messaging/send_dm_test.go`, `internal/core/messaging/send_dm_group_test.go`, and `test/integration/addonapi_dm_test.go` (SC-001, SC-002, SC-005, SC-007)
- [x] T057 [US1] Update `AGENTS.md`, CLI docs/examples, and public code comments for DM and DM-group flows, especially recipient validation, preview behavior, and canonical-target reporting (Maintainability, reviewability)

## User Story 2 - Send a message to an existing channel (Priority: P1)

**Goal**: Send a channel message to one exact accessible channel using canonical or alias-backed target resolution.

**Independent test criteria**: The CLI can preview and send a channel message to one resolved channel by exact channel name, channel ID, or exact alias-backed target, and it fails safely on ambiguity or inaccessibility before mutation.

- [x] T024 [US2] Implement channel target resolution and channel send use case in `internal/core/messaging/send_channel.go` and `internal/adapters/addonapi/channel_send.go` (FR-006, FR-019, FR-020, FR-022)
- [x] T025 [US2] Extend the message CLI for channel-send flags, preview output, and shared renderers in `internal/cli/message_cmd.go` and `internal/core/output/render.go` (FR-020, FR-023, FR-027)
- [x] T026 [US2] Add unit and contract coverage for channel send resolution, preview mode, and safe failures in `internal/core/messaging/send_channel_test.go` and `test/integration/addonapi_channel_send_test.go` (SC-001, SC-002, SC-005)
- [x] T058 [US2] Update `AGENTS.md`, CLI docs/examples, and public code comments for channel-send behavior, target resolution, and preview/live reporting after US2 lands (Maintainability, reviewability)

## User Story 3 - Compose messages that include supported mentions (Priority: P2)

**Goal**: Preserve authored mention and channel-link content in all in-scope composition actions without local rewriting or over-validation.

**Independent test criteria**: DM, DM-group, channel-send, and reply flows preserve authored mention-like tokens exactly in preview and live request shaping, and body text that resembles an alias never triggers body rewriting.

- [x] T027 [US3] Implement shared composed-message body handling that preserves authored mention and channel-link text without local alias expansion, inline mention validation/canonicalization, autocomplete requirements, or notification guarantees in `internal/core/messaging/body.go` and `internal/core/messaging/preview.go` (FR-038, FR-039, FR-040, FR-041, FR-042, FR-043, FR-044, FR-045)
- [x] T028 [US3] Add mention-preservation coverage across DM, channel, and reply use cases in `internal/core/messaging/body_test.go` and `internal/core/messaging/preview_test.go` (SC-008, SC-009, SC-011)
- [x] T059 [US3] Update `AGENTS.md`, message-body technical docs, and exported comments to make the no-rewrite, no-local-validation, and no-notification-guarantee rules explicit for future workers (Maintainability, reviewability)

## User Story 5 - Inspect a message thread as a first-class workflow (Priority: P2)

**Goal**: Inspect a selected thread root and ordered visible replies with actionable references for downstream actions.

**Independent test criteria**: Given a valid thread-root reference, the CLI returns the root message, ordered visible replies, explicit root/reply relationships, visible reactions/files when present, and safe structured errors for missing or inaccessible roots.

- [x] T029 [US5] Implement thread inspection use case and ordered thread view shaping in `internal/core/threads/get.go` and `internal/adapters/addonapi/threads.go` (FR-010, FR-010a, FR-029, FR-030)
- [x] T030 [US5] Add thread inspection CLI command and JSON rendering in `internal/cli/thread_cmd.go` and `internal/core/output/render.go` (FR-023, FR-047)
- [x] T031 [US5] Add unit and contract coverage for root/reply relationships, empty-reply threads, and inaccessible thread roots in `internal/core/threads/get_test.go` and `test/integration/addonapi_threads_test.go` (SC-006a, SC-010a)
- [x] T060 [US5] Update `AGENTS.md`, CLI docs/examples, and exported comments for thread inspection so root/reply relationships and actionable reference semantics remain clear during follow-on work (Maintainability, reviewability)

## User Story 6 - Reply to, react to, or remove a reaction from an existing channel message (Priority: P2)

**Goal**: Support practical follow-up actions against actionable channel messages with preview safety and explicit message confirmation.

**Independent test criteria**: The CLI can preview and execute reply, reaction-add, and reaction-remove flows for a valid channel message reference while failing safely on ambiguous, missing, inaccessible, or non-removable targets.

- [x] T032 [US6] Implement reply use case with explicit channel message references in `internal/core/messaging/reply.go` and `internal/adapters/addonapi/reply.go` (FR-011, FR-019, FR-020, FR-027)
- [x] T033 [P] [US6] Implement reaction add/remove use cases in `internal/core/reactions/service.go` and `internal/adapters/addonapi/reactions.go` (FR-012, FR-013, FR-020, FR-024)
- [x] T034 [US6] Add reply and reaction CLI commands with preview and structured output in `internal/cli/message_cmd.go` and `internal/cli/reaction_cmd.go` (FR-020, FR-023, FR-037)
- [x] T035 [US6] Add unit and contract coverage for reply preview, reaction add/remove success, and non-removable reaction errors in `internal/core/messaging/reply_test.go`, `internal/core/reactions/service_test.go`, and `test/integration/addonapi_reactions_test.go` (SC-002, SC-004, SC-005)
- [x] T061 [US6] Update `AGENTS.md`, CLI docs/examples, and exported comments for reply/reaction workflows, including message-reference requirements and actor-visible reaction semantics (Maintainability, reviewability)

## User Story 7 - Edit or delete an existing message (Priority: P2)

**Goal**: Support explicit single-message correction and deletion workflows with preview safety and truthful post-delete messaging.

**Independent test criteria**: The CLI can preview and execute edit and delete for one explicit message reference, confirms the acted-on message, and does not imply file retention after deleting a message that contained uploaded files.

- [x] T036 [US7] Implement single-message edit and delete use cases in `internal/core/messaging/edit.go`, `internal/core/messaging/delete.go`, and `internal/adapters/addonapi/message_mutations.go` (FR-013a, FR-013b, FR-048, FR-048a)
- [x] T037 [US7] Add edit and delete CLI commands with destructive preview messaging and JSON output in `internal/cli/message_cmd.go` and `internal/core/output/render.go` (FR-020, FR-023, FR-027, FR-037)
- [x] T038 [US7] Add unit and contract coverage for edit/delete preview, missing-message failures, and truthful delete output for file-bearing messages in `internal/core/messaging/edit_test.go`, `internal/core/messaging/delete_test.go`, and `test/integration/addonapi_message_mutations_test.go` (SC-002a, SC-004a, SC-018)
- [x] T062 [US7] Update `AGENTS.md`, CLI docs/examples, and exported comments for edit/delete flows, including destructive preview semantics and the rule against implying post-delete file retention (Maintainability, reviewability)

## User Story 8 - Transfer files with compatible local Pumble session access (Priority: P2)

**Goal**: Download visible files and upload one local file through session-backed flows, using desktop-session discovery first and browser fallback second.

**Independent test criteria**: The CLI can download one unambiguous visible file to a valid local destination, and it can upload one local file into a channel message, channel-thread reply, and direct message through distinct staged flows, while returning stage-specific errors for missing session state, invalid local input, ambiguous file selection, or failed upload/finalize/send stages.

- [x] T039 [US8] Implement desktop-first and browser-fallback session discovery services in `internal/core/files/session_resolution.go`, `internal/adapters/sessionstore/desktop.go`, `internal/adapters/sessionstore/browser.go`, and `internal/adapters/sessionstore/firefox.go` (FR-052, FR-053)
- [x] T040 [US8] Implement authenticated file-download selection, destination validation, and retrieval flow in `internal/core/files/download.go`, `internal/adapters/sessionapi/download.go`, and `internal/adapters/filehost/download.go` (FR-013d, FR-021a, FR-050, FR-051)
- [x] T041 [US8] Implement shared local-file validation and upload-stage state machine in `internal/core/files/upload.go`, `internal/core/files/local_input.go`, and `internal/adapters/sessionapi/uploads.go` (FR-013c, FR-013e, FR-049, FR-051)
- [x] T042 [US8] Implement the channel-message upload finalize/send flow in `internal/core/files/upload_channel_message.go` and `internal/adapters/sessionapi/upload_channel_message.go` (FR-013c, FR-013e, SC-016)
- [x] T043 [P] [US8] Implement the channel-thread reply upload finalize/send flow in `internal/core/files/upload_thread_reply.go` and `internal/adapters/sessionapi/upload_thread_reply.go` (FR-013c, FR-013e, SC-016)
- [x] T044 [P] [US8] Implement the direct-message upload finalize/send flow in `internal/core/files/upload_direct_message.go` and `internal/adapters/sessionapi/upload_direct_message.go` (FR-013c, FR-013e, SC-016)
- [x] T045 [US8] Add file download and upload CLI commands with stage-specific diagnostics and session-source reporting in `internal/cli/file_cmd.go` and `internal/core/output/render.go` (FR-023, FR-024, FR-051, FR-053)
- [x] T046 [US8] Add fixture-based parser coverage for desktop and browser session stores in `internal/adapters/sessionstore/desktop_test.go`, `internal/adapters/sessionstore/browser_test.go`, and `test/fixtures/sessionstore/` (SC-014, SC-015, SC-017)
- [x] T047 [US8] Add contract coverage for file download plus separate upload target flows for channel messages, thread replies, and direct messages in `internal/core/files/download_test.go`, `internal/core/files/upload_test.go`, `test/integration/sessionapi_file_download_test.go`, `test/integration/sessionapi_upload_channel_test.go`, `test/integration/sessionapi_upload_thread_test.go`, and `test/integration/sessionapi_upload_dm_test.go` (SC-014, SC-015, SC-016, SC-017)
- [x] T063 [US8] Update `AGENTS.md`, file-transfer technical docs, CLI help/examples, and exported comments for session resolution, staged file transfer, and the three distinct upload final-send flows (Maintainability, reviewability)

## User Story 9 - Configure the CLI, manage aliases, and choose output modes (Priority: P3)

**Goal**: Make the CLI reusable, safe, and scriptable through one local profile, alias CRUD, and consistent human/JSON output.

**Independent test criteria**: The CLI can initialize and validate one saved profile, prefer environment credentials when present, manage aliases locally, use aliases in lookup/send flows, and return structured success/failure envelopes across core commands.

- [X] T048 [US9] Implement config init, show, and validate use cases in `internal/core/auth/config_commands.go`, `internal/adapters/configstore/store.go`, and `internal/adapters/addonapi/validate.go` (FR-002, FR-003, FR-003a, FR-003b, FR-003e)
- [X] T049 [P] [US9] Implement alias add, update, list, and remove use cases in `internal/core/alias/commands.go` and `internal/adapters/configstore/aliases.go` (FR-014, FR-016, FR-026)
- [X] T050 [US9] Add config and alias CLI commands plus source-reporting output in `internal/cli/config_cmd.go` and `internal/cli/alias_cmd.go` (FR-003e, FR-023, FR-037)
- [X] T051 [US9] Add unit and integration coverage for config lifecycle, alias CRUD, alias-backed resolution, and JSON failures in `internal/core/auth/config_commands_test.go`, `internal/core/alias/commands_test.go`, and `test/integration/cli_config_alias_test.go` (SC-003, SC-006, SC-012, SC-013)
- [X] T064 [US9] Update `AGENTS.md`, operator-facing docs, and exported comments for config/alias/output behavior so credential-source reporting, local ownership, and alias rules remain explicit during later implementation slices (Maintainability, reviewability)

## Final polish

- [x] T052 [P] Update command help, examples, and operator guidance to reflect Linux-first support, desktop-first session discovery, browser fallback, and target-specific file-upload flows in `README.md` and `specs/001-local-pumble-cli/quickstart.md` (FR-023, FR-051, FR-052)
- [x] T053 Run the current verification matrix and capture any remaining gaps in `README.md` and `specs/001-local-pumble-cli/tasks.md` after `go test ./...`, the in-tree automated suites, and the current manual live-validation notes are reconciled (SC-001 through SC-018)
- [x] T066 Keep `specs/001-local-pumble-cli/contracts/json-output-contract.md` and `specs/001-local-pumble-cli/contracts/cli-command-surface.md` synchronized with the implemented CLI/output behavior whenever command flags, JSON envelopes, or stage-specific diagnostics change during implementation and polish (Maintainability, reviewability)

## Dependencies

- `T001` -> blocks all implementation tasks.
- `T004` through `T012` depend on `T001` and `T002`.
- `T013` depends on `T004` through `T012`.
- `T065` depends on `T011` and the validated prototype references under `scripts/`; it should land before deeper adapter contract coverage expands.
- `T014` through `T019` depend on `T008`, `T010`, `T011`, and `T012`.
- `T020` through `T023` depend on `T006`, `T008`, `T011`, `T012`, and discovery outputs from `T014`.
- `T024` through `T026` depend on `T008`, `T011`, `T012`, and conversation discovery from `T015`.
- `T027` and `T028` depend on `T020`, `T024`, and `T032` because mention preservation must be shared across all composition flows.
- `T029` through `T031` depend on `T016` and `T017`.
- `T032` through `T035` depend on `T010`, `T012`, `T016`, and `T017`.
- `T036` through `T038` depend on `T016`, `T017`, `T012`, and shared message-reference handling from `T010`.
- `T039` depends on `T004`, `T007`, and `T010`.
- `T040` depends on `T017` and `T039`.
- `T041` depends on `T039` and `T010`.
- `T042`, `T043`, and `T044` depend on `T041`; `T043` also depends on shared reply-target handling from `T032`; `T044` also depends on `T020`.
- `T045` depends on `T040` through `T044`.
- `T046` depends on `T039`.
- `T047` depends on `T040` through `T045` and `T046`.
- `T048` through `T051` depend on `T005`, `T006`, `T007`, `T009`, and `T012`.
- `T054` depends on `T001` through `T003`.
- `T055` depends on `T004` through `T013`.
- `T056` depends on `T014` through `T019`.
- `T057` depends on `T020` through `T023`.
- `T058` depends on `T024` through `T026`.
- `T059` depends on `T027` and `T028`.
- `T060` depends on `T029` through `T031`.
- `T061` depends on `T032` through `T035`.
- `T062` depends on `T036` through `T038`.
- `T063` depends on `T039` through `T047`.
- `T064` depends on `T048` through `T051`.
- `T052` depends on the command tasks for the implemented stories.
- `T053` depends on all prior implementation and test tasks.
- `T066` depends on the relevant implemented command/output slices and should be revisited whenever CLI or JSON contracts change.

## Parallel opportunities

- `T003` can run in parallel with `T004` and `T005` after `T001` and `T002`.
- `T065` can run in parallel with late foundation work once the adapter surfaces and prototype references are understood.
- `T007` can run in parallel with `T005` and `T006` once the package skeleton exists.
- `T015` can run in parallel with `T014` after the addon client and resolution primitives are ready.
- `T033` can run in parallel with `T032` because reactions and replies have separate adapter/use-case files.
- `T043` and `T044` can run in parallel after `T041` because thread-reply and direct-message upload flows have disjoint final-send implementations.
- `T049` can run in parallel with `T048` after configstore and alias core primitives are in place.
- `T052` can run in parallel with late-stage verification once command behavior is stable.
- `T054` through `T064` can each run after the corresponding implementation section they document and can often proceed in parallel with adjacent testing/polish work.
- `T066` can run in parallel with late-stage polish and review once command/output contracts stabilize.

## Coverage summary

- US1: `T020`-`T023`
- US2: `T024`-`T026`
- US3: `T027`-`T028`
- US4: `T014`-`T019`
- US5: `T029`-`T031`
- US6: `T032`-`T035`
- US7: `T036`-`T038`
- US8: `T039`-`T047`
- US9: `T048`-`T051`

## Identified gaps

- No planning blockers were identified from the authoritative bundle.
- The validated channel-message upload flow is grounded by live captures and live implementation checks.
- The session-backed thread-reply and direct-message upload final-send payloads are still inferred from the web app flow and should receive broader live validation in a follow-up tightening pass.
- File download was validated during probing and implementation but still has no redacted live capture committed in-tree.
- macOS and Windows session-store discovery remain intentionally out of scope for v1 and are not tasked here.
