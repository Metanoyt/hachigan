---
name: add-grafana-dashboard
description: Add or update a Grafana dashboard bundled with Hachigan's managed local profile. Use when authoring Prometheus, Loki, Tempo, or Istio dashboards, panels, or provisioning behavior.
---

# Add a Hachigan Grafana dashboard

## Where dashboards live

Add dashboard JSON under `internal/profiles/dashboards/`. `profiles.DashboardAssets` embeds and discovers every JSON file in that directory; `LocalDevPlan` provisions all discovered assets whenever the optional Grafana component is selected. Do not add a second filename allowlist. Keep the profile and tests aligned if provisioning behavior changes.

## Dashboard requirements

- Give each dashboard a stable UID beginning with `hachigan-`, a clear title, useful tags, and a description of the signals and requirements.
- Use the provisioned Prometheus datasource UID `hachigan-prometheus`. Add optional datasources only when their profile wiring exists.
- Prefer metrics and labels verified in Hachigan's bundled stack or provider queries. Resource metrics currently use namespace, pod, and container labels; a pod-name prefix can group Deployment replicas. Do not imply that this identifies a Kubernetes Service unless labels establish that mapping.
- Application golden signals need application-exported HTTP request counters and duration histograms. Hachigan does not instrument applications. The bundled nginx demo does not emit the expected application metrics.
- Istio request rate, response codes, source/destination relationships, and request duration need sidecars on communicating workloads and Prometheus scraping Istio telemetry. The default local profile does not enable the mesh. Request duration is not generic network latency.
- Container network byte counters show ingress/egress volume; they do not name communicating peers.
- Add a short text panel describing required telemetry and likely reasons for empty panels. Never fabricate data or imply missing series means a service is healthy.

## Authoring and validation

1. Inspect the metric queries and label names used by the relevant provider and profile. When a local stack is available, query Prometheus for the metric before relying on it.
2. Add or edit the JSON asset. Keep panel IDs unique within the dashboard and dashboard UIDs unique across assets.
3. Check the JSON parses, includes a non-empty title and panels, and preserves the `hachigan-` UID convention.
4. Verify automatic inclusion in a plan created with `LocalDevPlan(..., true)`; add a regression test if provisioning code or asset discovery changes.
5. Run `go test ./internal/profiles`, then `go test ./...` for code changes. If Helm is available, render the Grafana component's pinned chart values to confirm the dashboard ConfigMaps are accepted.
6. Update the README and nearest `AGENTS.md` when dashboard inventory, data requirements, or provisioning behavior changes. Record live-cluster observations in `docs/live-validation.md`; do not claim cloud acceptance from local-only checks.

Consult the [Istio standard metrics reference](https://istio.io/latest/docs/reference/config/metrics/) when using mesh metrics.
