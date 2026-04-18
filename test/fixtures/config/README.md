# Config fixtures

These fixtures support permission, profile-shape, and credential-selection tests.

- `profile_valid.json` contains a representative saved profile payload shape.
- Permission-focused tests intentionally create runtime files with different modes inside `t.TempDir()` rather than relying on static fixture file metadata.
