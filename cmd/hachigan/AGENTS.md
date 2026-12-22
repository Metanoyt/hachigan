# CLI entry point

This package owns flag parsing, configuration loading, construction of providers/services, command dispatch, and launching the Bubble Tea UI.

- Keep flag help and user-facing command behavior aligned with the README.
- Prefer routing behavior through internal packages instead of embedding provider, lifecycle, or domain logic in `main.go`.
- Read-only commands must remain read-only. Any mutation path must show its target/effect and obtain explicit confirmation.
- Keep secrets out of output and diagnostics; send actionable errors to stderr and exit nonzero on command failure.
- Cover command-level branches with package tests when practical; otherwise keep logic in testable internal packages.
