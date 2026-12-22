# Internal packages

Packages under this directory implement Hachigan's application layers. Preserve the boundaries in [../docs/architecture.md](../docs/architecture.md):

- Shared types belong in `domain` or `observability`, not in provider packages.
- Provider adapters own network/Kubernetes API details and normalize responses before returning them.
- `orchestrator` composes providers; it should not render terminal styles.
- `tui` presents views and user actions; it should not construct raw API queries.
- `lifecycle` manages only ownership-verified Hachigan Helm releases. `operations` handles workload mutation authorization and scope.
- Configuration and profile inputs are untrusted: validate URLs, profile identities, override scope, and any values before use.

Add focused tests in the package for mapping, query, permission, and failure behavior. Preserve useful partial results when optional integrations fail.
