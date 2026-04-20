# Security Policy

## Supported versions

Security fixes are made against the current `main` branch.

## Reporting a vulnerability

Please do not open public GitHub issues for suspected security vulnerabilities.

Instead, report them privately to the maintainer with:

- a description of the issue
- affected commands or files
- reproduction steps or proof of concept
- impact assessment if known

If no dedicated private security channel is available yet, contact the maintainer directly and avoid publishing exploit details until the issue has been assessed and patched.

## Scope notes

Areas especially worth reporting responsibly:

- credential handling
- config-store trust enforcement
- local session-store discovery and cookie/token handling
- authenticated file download/upload behavior
- path traversal, symlink, or overwrite risks
- command/output behavior that could leak secrets
