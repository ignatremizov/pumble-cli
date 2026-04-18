# Pumble CLI Constitution

## Core Principles

### I. Local-First Operation
The project MUST run as a local command-line tool that talks directly to the official Pumble API. Core workflows MUST work without any hosted middleware, remote MCP dependency, or third-party proxy service.

### II. Human-Centric CLI Contract
The CLI MUST support both human-readable and structured output. Commands SHOULD expose stable flags, clear exit codes, and `--json` output for automation. Errors MUST be actionable and identify the failed target or lookup.

### III. Alias Resolution Is a First-Class Feature
User targeting MUST support explicit identifiers such as email and user ID, plus a local alias layer for shorthand names. Alias resolution MUST be deterministic, auditable, and fail safely on ambiguity.

### IV. Testable Adapters and Pure Core Logic
Business logic such as alias resolution, target selection, payload building, and output formatting MUST be isolated from transport concerns so it can be tested without live API calls. Network integration MUST be behind narrow adapters.

### V. Minimal Surface, Incremental Delivery
The project SHOULD start with the smallest command set that delivers real value: discovery, direct messaging, and configuration needed for those flows. New commands MUST justify their complexity and reuse existing primitives when possible.

## Sources of Truth

- **Requirements, scope, and status**: Spec-Kit artifacts in `specs/`
- **Engineering standards and decision rules**: This constitution until a repo-level `AGENTS.md` exists

## Quality Gates

- Every user-facing command MUST have at least one automated test that covers its intended behavior or parser contract.
- Alias matching logic MUST have tests for exact matches, shorthand matches, ambiguity, and not-found cases.
- Commands that mutate remote state MUST support a dry-run or similarly inspectable mode before broader expansion of the command surface.

## Workflow

- Specifications MUST define user-facing workflows before implementation details.
- Plans MUST document authentication handling, config storage, alias persistence, and error semantics.
- Tasks MUST keep file ownership and command boundaries explicit enough for parallel implementation when needed.

## Governance

This constitution governs feature specs, plans, and implementation choices for this repository. Amendments require updating this file alongside the relevant feature artifacts that depend on the changed rule.

**Version**: 1.0.0 | **Ratified**: 2026-04-18 | **Last Amended**: 2026-04-18
