# Permissions and data handling

This guide describes the Kubernetes and backend access used by the current CLI and the bundled local profiles. Actual authorization is determined by the active kubeconfig identity and cluster policy. Hachigan does not install a dedicated least-privilege user or preflight all permissions; denied API calls should be treated as evidence that the selected identity lacks access.

## Command permission matrix

| Operation | Kubernetes access required | Effect |
| --- | --- | --- |
| TUI, `--status`, `--mesh-inventory` | Read namespaces, pods, deployments, replica sets, stateful sets, daemon sets, services, events, and supported Istio resources as applicable; list nodes for cluster summary | Read-only inventory. Telemetry endpoints are queried only when configured. |
| `--plan local-dev`, `--plan istio-sidecar` | Read active context; local tools and chart repositories must be available | Preview only; no cluster mutation. |
| `--logs-scope-status`, `--mesh-scope-status` | Get/list namespaces | Read-only enrollment status. |
| `--enable-logs-for`, `--disable-logs-for` | Get and patch the named namespace | Mutates only `hachigan.dev/logs-enabled`; requires confirmation. |
| `--enable-mesh-for`, `--disable-mesh-for` | Get and patch the named namespace | Mutates only `istio-injection`; requires confirmation. Existing pods need a restart for injection changes. |
| Workload restart/scale actions | SelfSubjectAccessReview plus patch on the target workload or scale subresource | Mutates only the confirmed workload after authorization review. |
| Install/upgrade/remove local-dev | Helm access to the target namespace, create namespace if absent, read release metadata across namespaces for ownership checks; chart-specific RBAC resources are cluster-scoped | Installs/upgrades/removes selected Hachigan-owned releases. Prometheus and Alloy require cluster-wide discovery/read access in this profile. |
| Install/remove istio-sidecar | Helm access to `istio-system`, cluster-scoped CRD/RBAC creation and deletion as rendered by Istio charts | Installs/removes the Hachigan-managed Istio control plane. Namespace enrollment is separate. CRDs or other shared cluster resources may remain after removal. |
| `--provision-dashboards` | No Kubernetes mutation; configured Grafana API access and `HACHIGAN_GRAFANA_TOKEN` | Writes only reserved Hachigan datasource and dashboard UIDs after confirmation. |

The local-dev profile is intended for a disposable development cluster. Prometheus discovers Kubernetes objects cluster-wide. Alloy's profile ClusterRole is limited to core API resources `namespaces`, `pods`, and `pods/log`, with `get`, `list`, and `watch`; it has no node, Secret, event, endpoint, or monitoring-CRD permissions. These pod and pod-log permissions still span namespaces so Alloy can discover user-selected namespaces. The opt-in label controls intended ingestion, not the collector's underlying ability to read pod logs. Review rendered RBAC before use on a shared cluster.

## Backend connection expectations

Connected Prometheus, Loki, Tempo, Grafana, and ArgoCD are treated as external systems. Hachigan queries configured read endpoints without adopting or managing their resources. Dashboard provisioning is the exception and requires an explicit Grafana token and confirmation. Use HTTPS for remote authenticated endpoints; loopback HTTP is supported for local development. Avoid credentials in endpoint URLs and config files.

## Collected data and retention

Alloy reads Kubernetes pod logs through the API for namespaces labeled `hachigan.dev/logs-enabled=true`. Logs can include credentials, personal information, request bodies, and other application payloads. Hachigan does not redact log contents before forwarding. Enroll only namespaces whose logs are appropriate for the target Loki and restrict Loki access accordingly.

The bundled local profile uses single-replica Loki with authentication disabled, local filesystem storage, no persistent volume, and no configured retention deletion. Treat its service as accessible to trusted workloads and users in the disposable cluster; do not expose it to shared or untrusted networks. Data is disposable and may be lost on restart or removal. External Loki retention, authorization, storage, and deletion are controlled by that Loki operator, not Hachigan.

The optional local Tempo profile exports traces from Alloy with TLS verification disabled for the in-cluster development endpoint. Do not use that setting as a remote or shared-cluster security model. Trace attributes and span events can also contain sensitive application data.

Prometheus retention is configured by the selected profile or override; the default local-dev profile uses 15 days with persistence disabled. Review the rendered plan when applying a preset or override.

## Scope and cleanup

Namespace enrollment commands alter only their documented namespace label and can be reversed with the matching disable command. Removing a Hachigan profile removes only releases that pass Hachigan ownership checks. It does not automatically remove namespace labels, application workloads, external backend resources, or all possible cluster-scoped resources created by third-party charts. Inspect the rendered plan and cluster state before cleanup.
