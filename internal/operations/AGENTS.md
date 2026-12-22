# Workload operations

This package coordinates supported workload mutations and authorization checks.

- Keep the operation set narrow and resource-specific.
- Check authorization before issuing a mutation and propagate denial/API errors without retrying as a broader operation.
- Carry namespace, resource name, action, and intended effect through to confirmation and result reporting.
- Test denied, stale, and API-error paths as well as successful actions.
