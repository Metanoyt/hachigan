# ArgoCD provider

ArgoCD support is read-only HTTP API discovery. Keep sync, refresh, and other ArgoCD mutation out of this package unless the product contract and ArgoCD-specific authorization are explicitly redesigned.

- Require an explicit application destination namespace where needed for safe identity.
- Keep tokens out of YAML, URLs, errors, and test output; use the configured secret mechanism.
- Test API parsing and malformed/partial responses without a live ArgoCD server.
