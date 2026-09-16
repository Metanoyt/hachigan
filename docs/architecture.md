# Architecture

Hachigan uses a small layered design so terminal UI code does not know about raw Kubernetes APIs.

## Layers

`cmd/hachigan` starts the CLI, loads flags/config, and launches Bubble Tea.

`internal/config` owns local settings such as kubeconfig path, refresh interval, and optional namespace filters.

`internal/domain` defines normalized app-wide models: cluster summaries, applications, workloads, services, references, and health values. Health derivation lives here because multiple layers consume the same rules.

`internal/providers/kubernetes` is the only package that talks to client-go. It lists namespaces, Deployments, StatefulSets, DaemonSets, and Services, then maps Kubernetes resources into domain models before returning data to the rest of the app. Provider-local mapping helpers keep raw Kubernetes types and label interpretation out of TUI/orchestrator code.

`internal/orchestrator` assembles provider snapshots into screen-facing view data for overview, application list, application detail, and cluster inventory. It should combine providers in later phases, but should avoid owning integration-specific Kubernetes mapping.

`internal/tui` owns rendering, navigation, key handling, refresh state, loading state, and user-facing error display. It consumes orchestrator views and domain models only.

## Application Grouping

Kubernetes has no universal application object. P1.5 keeps the heuristic intentionally pragmatic and centralized in the Kubernetes provider:

1. Prefer `app.kubernetes.io/name`
2. Otherwise use `app`
3. Otherwise fall back to the object name

Deployments, StatefulSets, DaemonSets, and Services all use the same label precedence. Workloads and services with the same derived app name and namespace are grouped into one `domain.Application`.

This should be revisited in P4 when GitOps metadata or ArgoCD applications can augment the heuristic.

## Health Derivation

Workload health is derived from desired and ready counts:

- desired equals ready and desired is greater than zero: `ok`
- some ready but not all desired: `warning`
- zero ready while desired is greater than zero: `critical`
- otherwise: `unknown`

Application health aggregates workload health with critical taking precedence, then warning, then ok, then unknown. Services do not currently affect health.

## Future Providers

Provider placeholders exist for Prometheus, Loki, Grafana, ArgoCD, and Istio. Later phases should add narrow provider interfaces and keep integration-specific objects inside their provider package.

The orchestrator layer is where future provider data should be combined into product views. For example, a future application detail screen may combine Kubernetes workloads with Prometheus SLOs, Loki logs, ArgoCD sync state, and Istio traffic. Those features remain deferred until P2-P5.
## P2 observability

The UI consumes `observability.Service` snapshots through the orchestrator. Prometheus and Loki clients are provider implementations; their schemas and HTTP APIs do not cross into `tui/`. Metrics are expressed as capabilities (request rate, error rate, p95 latency, CPU, memory), selected through profiles so future query schemas can be added without changing screens. Logs are historical query-range results; live tailing remains a future extension.

Infrastructure health comes from Kubernetes readiness. Operational health is derived independently from available observability signals, and unavailable providers do not hide infrastructure data.
