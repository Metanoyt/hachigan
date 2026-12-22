# Provider adapters

Each child package adapts one external API or Kubernetes API to shared Hachigan types. Keep raw API structures, query strings, authentication, and response parsing inside the owning provider.

- Reuse shared URL/HTTP security helpers where applicable; do not follow unsafe redirects or leak bearer tokens across origins.
- Bound query ranges, result counts, and response sizes. Return useful errors without exposing credentials or sensitive payloads.
- External integrations are read-only except for the explicitly documented Grafana provisioning operation.
- Normalize at the provider boundary and keep provider failures isolated so other signals remain available.
- Add request-shape and failure-path tests using local fakes; tests must not require a live cluster or external service.
