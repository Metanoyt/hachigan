# Hachigan

Hachigan is a Go + Bubble Tea terminal console for browsing a local Kubernetes platform. The current app focuses on Kubernetes inventory and application shape: cluster overview, logical applications, application detail, and namespace/workload/service inventory.

Currently the project is a foundation release. It opens a TUI against the current kubeconfig context, derives basic applications from Kubernetes objects, and lets you browse cluster overview, applications, application details, and cluster inventory.

## What it Implements

## Current Scope

- Bubble Tea TUI with overview, applications, application detail, and cluster inventory screens
- YAML config loading for kubeconfig override, refresh interval, and namespace filtering
- Kubernetes provider using client-go
- Normalized domain models for cluster summaries, applications, workloads, services, and health
- Workload coverage for Deployments, StatefulSets, and DaemonSets
- Application grouping by `app.kubernetes.io/name`, then `app`, then object name fallback
- Readiness-based health derivation and app health aggregation
- Local k3d bootstrap with demo workloads and services

## What P1.5 Improved

- Centralized Kubernetes-to-domain mapping inside `internal/providers/kubernetes`
- Kept raw Kubernetes API types out of TUI and orchestrator code
- Made workload health rules consistent across supported workload kinds
- Strengthened app grouping so workloads and services follow the same label precedence
- Improved refresh behavior so existing data remains visible when a refresh fails
- Added focused unit tests for health, grouping, workload mapping, and orchestrator transformations
- Expanded local demo manifests to include Deployment, StatefulSet, DaemonSet, and Services

## Quickstart

Prerequisites: Go, kubectl, and k3d.

Create a local k3d cluster and apply demo resources:

```sh
make local-cluster-up
```

Run Hachigan against the active kubeconfig context:

```sh
make run
```

Use an explicit kubeconfig:

```sh
go run ./cmd/hachigan --kubeconfig ~/.kube/config
```

Use a config file:

```yaml
kubeconfig: ~/.kube/config
refreshInterval: 30s
namespaces:
  - default
  - hachigan-demo
```

```sh
go run ./cmd/hachigan --config hachigan.yaml
```

Reapply the sample resources after editing them:

```sh
make local-sample-apply
```

Tear down the local cluster:

```sh
make local-cluster-down
```

## Navigation

- `1`: overview
- `2`: applications
- `3`: cluster inventory
- `up/down` or `j/k`: move selection
- `enter`: open application detail
- `esc` or `backspace`: return from detail
- `r`: refresh
- `q`: quit

## Deferred to P2+

Prometheus, Loki, Grafana, ArgoCD, Istio, Helm operations, traces, port-forwarding, rollout actions, and richer platform operations are intentionally deferred. Placeholder provider directories and planning notes remain in the repo so those integrations have a clear future home without entering the P1.5 scope.

## Test

```sh
make test
```

The Makefile points Go at a repo-local `.gocache`, which keeps local and sandboxed test runs reproducible.
