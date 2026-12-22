# Profiles and plans

This package embeds versioned local-dev and Istio profile YAML, merges allowed overrides, and renders deterministic review plans.

- Keep chart identity, repository, namespace, component scope, optional selection, and cleanup semantics protected from user overrides.
- Pin chart versions and describe expected resources, permissions, local-only security settings, data retention, and removal behavior.
- Local Alloy collection must keep the namespace opt-in filter fail-closed (`keep` only when the enrollment label is exactly `true`). The filter does not reduce Alloy's RBAC read scope.
- Every `internal/profiles/dashboards/*.json` asset is automatically embedded, validated, and included in each Hachigan-managed Grafana profile. Do not maintain a second dashboard filename allowlist.
- Dashboard queries must use labels/metrics supported by the bundled profile or state optional integration/instrumentation requirements. Keep Kubernetes resource signals distinct from app HTTP and Istio traffic signals.
- Keep profile plan output useful before mutation; do not claim chart rendering or live validation unless evidence exists.
- Update tests for plan stability, override rejection/merge behavior, and security-sensitive configuration.
