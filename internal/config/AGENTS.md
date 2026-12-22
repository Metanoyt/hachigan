# Configuration

This package loads the user's YAML configuration and environment-backed secrets/settings.

- Treat config files and environment values as untrusted input; validate endpoints before clients are built.
- Keep secret values out of errors, logs, plans, and serialized diagnostics.
- Make defaults and precedence explicit and stable. Update `hachigan.example.yaml` and tests when the config schema or behavior changes.
- Do not place credentials in example config; use environment variables for secrets.
