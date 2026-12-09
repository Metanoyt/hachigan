# Tempo tracing

Tempo is optional in `local-dev` through `--with-tempo`. The profile uses the Grafana Community monolithic chart with disposable local storage. When selected, Alloy opens OTLP/gRPC 4317 and OTLP/HTTP 4318 and exports traces to Tempo. Hachigan searches using the shared application identity (`service.name` and `service.namespace`) and displays matching trace IDs with Grafana Explore links.

Apply `deploy/local/sample-traces.yaml` to run the explicit OpenTelemetry `telemetrygen` sample. This workload emits demo spans; Hachigan does not add SDKs or auto-instrument other applications. See [the roadmap](../../../docs/roadmap.md) for pending live-cluster acceptance.
