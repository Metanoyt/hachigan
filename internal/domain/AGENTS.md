# Domain models

This package defines normalized, provider-independent cluster and application types.

- Keep Kubernetes and backend SDK types out of these models.
- Model infrastructure readiness, operational signal availability, and traffic/routing health as distinct concepts.
- Prefer explicit optional/unknown states over values that imply missing telemetry means unhealthy.
- Update mapping and model tests when changing identity, readiness, or health semantics.
