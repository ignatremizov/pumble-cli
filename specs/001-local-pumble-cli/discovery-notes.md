# Discovery and history implementation notes

This note records the first grounded discovery/history slice that now exists in code.

## Addon endpoints used

The implementation is grounded against the generated addon OpenAPI exposed at `https://pumble-api-keys.addons.marketplace.cake.com/api-docs`.

Current discovery/history calls use:

- `GET /listUsers`
- `GET /listChannels`
- `GET /getChannel`
- `GET /listMessages`
- `POST /searchMessages`

The grounded `/listMessages` payload is a top-level object with a `messages` field. The adapter still tolerates the older bare-array shape as backward-compatible input, but the in-tree synthetic fixtures already use the wrapped payload.

The grounded `/getChannel` payload is a wrapped live response, but the adapter still tolerates the older flat synthetic channel object used by existing tests while fixture migration remains incomplete.

## Visibility scope

- All discovery, history, and search results are visibility-scoped.
- Output must describe the returned set as the visible subset available to the configured API key.
- Commands must not imply that the result set is a complete workspace inventory.
- Invalid discovery enum-like filters such as conversation `--kind` values must fail locally instead of widening to broader result sets.
- Explicitly empty required lookup queries such as `user lookup --query ''` or `conversation lookup --query ''` must fail locally before auth or remote discovery work.
- User-directory enrichment for conversation participants and message authors is best-effort. Discovery, history, and search must continue with visible user IDs when `/listUsers` is unavailable.
- Channel-only discovery must remain usable when `/listUsers` is unavailable; explicit `--channel-id` / `--channel-name` send/upload flows should resolve through `/getChannel` instead of requiring full visible-conversation enrichment.
- `message history` and `message search` must validate channel-selector shape before credential loading so malformed local input is reported as a local selector/config error, not as missing auth.
- `message search --query ''` must also fail locally before auth loading when empty after trimming.
- Explicit `message history --limit` values must remain bounded input: non-positive values are rejected locally and by the service layer instead of widening back to the default history size.

## Channel-only history/search boundary

- `message history` and `message search` are intentionally channel-only in v1.
- The implementation does not imply DM history, DM search, or workspace-wide search.
- After resolving a channel via `GetChannel`, history/search must reuse exactly one canonical resolved channel selector for downstream `/listMessages` and `/searchMessages` calls instead of the raw user input, preferring `channelId` when the resolved channel exposes one.
- After resolution, history/search must still verify that the resolved conversation is `kind=channel` and that a canonical downstream selector exists before any `/listMessages` or `/searchMessages` request is sent.
- DM and DM-group discovery keep channel-only fields absent; only `kind=channel` results populate `channelId` and `channelName`.

## Explicit message and file references

- History and search shape every message into an explicit message reference with `messageId` and channel context.
- Human-readable output preserves thread-reply context when a visible result is a thread reply.
- Human-readable conversation lookup output preserves canonical conversation/channel identifiers for follow-up actions, not just display labels.
- Visible reactions are preserved when upstream exposes them.
- Visible file and attachment metadata are preserved in both human and JSON output as explicit file references with per-file `locatorState`, rather than being collapsed into one opaque download token.
- Duplicate-looking visible file references without a stable locator such as `fileId` or `path` are marked `locatorState=ambiguous` so terminal users can see that a unique follow-up target cannot be inferred.
- Optional timestamps remain absent in JSON output when upstream omitted them; the CLI must not invent year-0001 placeholder timestamps.
