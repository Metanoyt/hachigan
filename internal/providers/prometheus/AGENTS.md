# Prometheus provider

This package owns PromQL conventions and normalization of application and optional mesh metrics.

- Bound query time ranges and avoid embedding untrusted label values without correct escaping.
- Keep supported metric names, labels, and missing-signal behavior explicit in provider docs.
- Do not treat absent application metrics as failed Kubernetes readiness or invent instrumentation.
- Test query construction and response normalization with representative API fixtures.
