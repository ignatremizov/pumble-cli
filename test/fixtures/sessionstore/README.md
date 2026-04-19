# Session-store parser fixtures

These JSON payloads are the stable source material used by the Linux session-store
parser tests. The tests generate temporary SQLite and LevelDB stores from these
payloads instead of committing copied browser/app databases directly.

Current fixtures:

- `desktop_state.json`
- `browser_state.json`

The JWT token field is replaced in tests with a synthetic token carrying stable
workspace and workspace-user claims.
