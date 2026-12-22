# Setup status

This package reports read-only Kubernetes context, dependencies, and explicitly configured provider reachability.

- Status checks must not install, adopt, or mutate resources.
- Do not probe implicit localhost defaults as if the user configured them.
- Keep endpoint errors sanitized and report each optional integration independently.
- Test missing config, unreachable endpoints, and partial availability.
