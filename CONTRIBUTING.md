# Contributing

Thanks for contributing to `pumble-cli`.

## Ground rules

- Keep changes scoped and reviewable.
- Follow the existing Go/Cobra package structure.
- Do not mix unrelated refactors into feature or bug-fix changes.
- Keep docs and contracts in sync with behavior when implementation changes.

## Development workflow

1. Create a branch from `main`.
2. Make the smallest coherent change that solves the problem.
3. Add or update tests near the changed behavior.
4. Run:

```bash
go test ./...
golangci-lint run ./...
```

5. Update relevant docs:
   - `README.md`
   - `AGENTS.md`
   - `specs/001-local-pumble-cli/contracts/`
   - other implementation notes under `specs/001-local-pumble-cli/`

## Style

- Use `gofmt`.
- Keep exported Go identifiers documented.
- Prefer exact, factual CLI/help text over vague prose.
- Preserve the local-first design and the separation between:
  - addon API key flows
  - session-backed file-transfer flows

## Pull requests

Good pull requests usually include:

- a clear summary of behavior changes
- rationale for the change
- tests run
- docs updated where needed
- any remaining caveats or follow-up work

## DCO and AI-assisted contributions

This repository includes a Developer Certificate of Origin:

- [DEVELOPER_CERTIFICATE_OF_ORIGIN](DEVELOPER_CERTIFICATE_OF_ORIGIN)

If you use AI assistance, also review:

- [AI_POLICY.md](AI_POLICY.md)
- [AI_DCO_ADDENDUM.md](AI_DCO_ADDENDUM.md)

## Reporting bugs

When reporting a bug, include:

- command used
- expected behavior
- actual behavior
- `--json` output if available
- platform details relevant to session discovery
- steps to reproduce
