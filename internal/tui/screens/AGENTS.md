# TUI screens

This folder renders user-facing screen views from normalized state/view models.

- Rendering should be deterministic and should not perform network or Kubernetes calls.
- Keep missing telemetry and query errors distinct from infrastructure health.
- Preserve clear labels and concise next steps; update snapshot/string tests for visible behavior.
