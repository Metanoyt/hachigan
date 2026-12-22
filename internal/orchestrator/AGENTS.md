# Orchestration

This package assembles Kubernetes inventory and optional provider results into UI-ready view models.

- Keep provider construction and raw API details outside this package.
- Preserve successful inventory and signals when an optional integration fails; expose availability/error states clearly.
- Keep infrastructure, application behavior, and mesh/routing dimensions separate.
- Avoid terminal styling and interaction logic here. Test composition with stubs.
