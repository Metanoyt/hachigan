# Grafana provider

This package builds filtered dashboard/Explore links and provisions only Hachigan-reserved resources.

- Keep stable dashboard and datasource UIDs centralized and Hachigan-prefixed.
- Dashboards are profile assets under `internal/profiles/dashboards` and are bundled automatically with Hachigan-managed Grafana installs. Keep the dashboard skill and profile tests aligned with provisioning behavior.
- Preserve namespace, app/service, and bounded time filters in generated links.
- Provisioning must touch only reserved UIDs, require configured endpoints/token, and show the intended changes before confirmation.
- Keep unrelated Grafana resources untouched; test URL encoding and API request boundaries.
