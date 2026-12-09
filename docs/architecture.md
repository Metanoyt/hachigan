# Architecture

Hachigan keeps the terminal UI independent of Kubernetes and integration APIs:

- `cmd/hachigan` loads configuration and starts the CLI or TUI.
- `internal/domain` contains normalized cluster, application, workload, service, and health models.
- `internal/providers` contains Kubernetes and external service clients. Raw API types stay inside these packages.
- `internal/observability` combines normalized metrics, logs, traces, and mesh signals.
- `internal/operations` validates workload mutations and performs authorization preflight.
- `internal/profiles` builds deterministic plans; `internal/lifecycle` applies changes only to Hachigan-managed releases.
- `internal/orchestrator` assembles screen-ready views; `internal/tui` owns navigation, rendering, and confirmation flow.

Keep stack lifecycle, collection scope, and telemetry reads as separate concerns. Preserve partial results when an optional provider fails, and explain missing signals without implying instrumentation. Keep infrastructure health, operational health, and traffic/routing health as separate dimensions. Use mesh configuration as the source of truth for route inventory; runtime traffic metrics are optional enrichment. Mutations should show their target and consequence before confirmation. Connected resources remain read-only; lifecycle actions target explicitly Hachigan-owned resources.

See the [README](../README.md) for supported workflows and [roadmap](roadmap.md) for app goals, security review, and pending acceptance checks.
