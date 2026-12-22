# Kubernetes provider

This package owns Kubernetes clients, inventory reads, resource mapping, namespace enrollment, and supported workload actions.

- Convert Kubernetes API objects into shared domain models here; do not leak client-go objects to UI packages.
- Keep inventory reads bounded and preserve namespace/resource scope. Report partial provider failures without discarding successful reads.
- Mutations must target the confirmed namespace/resource, preserve unrelated labels/fields, and fail closed on authorization errors or stale targets.
- Use SelfSubjectAccessReview for supported workload actions before mutation. Namespace label changes must touch only Hachigan's enrollment label or the Istio injection label.
- Test with fake clients and verify both successful changes and denial/error behavior.
