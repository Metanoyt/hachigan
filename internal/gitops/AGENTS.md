# GitOps metadata

This package reads ArgoCD application metadata and formats it for Hachigan views.

- Keep discovery read-only and avoid implying that Kubernetes permissions authorize ArgoCD mutations.
- Validate destination identity and sanitize repository/URL fields before display.
- Add fixture tests for incomplete and malformed API data.
