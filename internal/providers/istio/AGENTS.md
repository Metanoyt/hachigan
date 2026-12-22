# Istio provider

Istio route and policy inventory comes from configured Istio resources. Prometheus mesh metrics are optional enrichment and must not gate route display.

- Keep mesh request signals distinct from application metrics and traces.
- Use destination namespace/application labels for traffic queries and surface missing traffic as unavailable, not as proof that no route exists.
- Namespace injection enrollment is handled through the Kubernetes namespace mutation path; keep its label and restart implications documented.
- Test query selectors and API mapping with fixtures.
