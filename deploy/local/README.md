# Local k3d Bootstrap

The local development target is a k3d cluster named `hachigan`. The sample manifest creates `hachigan-demo` with a Deployment, StatefulSet, DaemonSet, and two Services so the TUI exercises the P1.5 workload and grouping paths.

## Create a test cluster

```sh
make local-cluster-up
```

This creates the cluster, switches kubeconfig to `k3d-hachigan`, and applies `deploy/local/sample-workloads.yaml`.

## Run Hachigan

```sh
make run
```

Or pass an explicit kubeconfig:

```sh
go run ./cmd/hachigan --kubeconfig ~/.kube/config
```

## Reapply sample resources

```sh
make local-sample-apply
```

## Tear down

```sh
make local-cluster-down
```
## Optional observability

Install Prometheus and Loki in the local cluster using the upstream Helm charts, then expose them locally (for example, `kubectl port-forward svc/prometheus-server 9090:80` and `kubectl port-forward svc/loki 3100:3100`). Hachigan defaults to those localhost endpoints. Grafana may be installed for dashboards, but Hachigan only reserves a future metadata/deep-link provider and does not recreate Grafana in the TUI.
