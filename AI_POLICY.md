# AI Contribution Policy

This project welcomes AI-assisted contributions. Think of AI like a power tool:
it can speed up work, but the contributor remains fully responsible for the
result. This policy explains expectations for AI-assisted code and documents the
legal and ethical considerations we follow. It is not legal advice.

Last reviewed: 2026-04-20

## Summary

- AI-assisted code is allowed.
- Contributors are responsible for reviewing, testing, and understanding the
  code they submit.
- Contributors must have the rights to submit any AI-assisted code under this
  project's license.
- Disclosure of substantial AI assistance is strongly recommended.

## Why AI assistance is allowed

AI tools are treated like other productivity tools. Contributors have always
reused patterns, references, and snippets from documentation and public sources.
AI can help, but it does not change the contributor's responsibility for
correctness, security, maintainability, and licensing.

## Contributor responsibilities

If you use AI to help with a contribution, you must:

- review and understand the code
- test the code you submit
- ensure the code is compatible with this project's license
- ensure you have the right to submit the code, including any third-party
  material an AI tool may have reproduced

Strongly recommended:

- if AI assistance was substantial, mention it in the PR or commit message

See also [AI and the DCO](AI_DCO_ADDENDUM.md).

## Legal and compliance notes

AI providers commonly state that users own or may use generated output, but
they generally do not guarantee that output is original, correct, or
non-infringing. Contributors must still verify that generated output does not
improperly copy third-party code or documentation and must comply with the
provider's terms of use.

This means contributors remain responsible for:

- copyright and license compatibility
- attribution where required
- accuracy and security
- avoiding the inclusion of secrets or confidential data in prompts

## Practical guidelines

For AI-assisted code, contributors should:

- keep changes small and reviewable
- run tests and add tests when behavior changes
- rewrite suspiciously derivative output instead of trusting it blindly
- avoid pasting proprietary or confidential material into prompts

## How maintainers review AI-assisted code

AI-assisted contributions are reviewed like any other contribution, with extra
attention to:

- licensing
- security
- clarity of authorship and responsibility
- correctness under tests and review

Maintainers may request clarification or changes, and may reject contributions
that are hard to verify or appear to include third-party code without proper
attribution.

## Questions

If you are unsure whether a contribution is appropriate, open an issue or ask
before submitting a large change.
