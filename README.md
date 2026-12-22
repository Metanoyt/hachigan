# Hachigan

Hachigan is a Go + Bubble Tea tool for working with Kubernetes projects. It currently provides cluster and application inventory, workload operations, optional Prometheus metrics, Loki logs, Tempo traces, Istio mesh traffic signals, and optional ArgoCD metadata.

Currently the project is a foundation release. It opens a TUI against the current kubeconfig context, derives basic applications from Kubernetes objects, and lets you browse cluster overview, applications, application details, and cluster inventory.

## What it Implements

Run a read-only setup report with `go run ./cmd/hachigan --status`. It prints the active Kubernetes context, namespaces, services, and discovery/reachability for Prometheus, Loki, Alloy, Istio, Grafana, and Tempo. Only endpoints explicitly set in the YAML config are probed; the built-in localhost defaults are not treated as configured. The command does not install or modify resources.

Review the initial local profile with `go run ./cmd/hachigan --plan local-dev`. Add `--with-grafana` for optional Grafana or `--with-tempo` for optional Tempo and the Alloy OTLP trace receiver. The plan lists pinned charts, namespace and cluster scope, expected resource types, local port-forward endpoints, and cleanup behavior. It is preview only; no resources are applied. See [the profile definition](internal/profiles/local-dev.yaml) for the versioned profile data.

Install or remove the local profile with `go run ./cmd/hachigan --install local-dev` and `go run ./cmd/hachigan --remove local-dev`; each command shows its plan and requires typing `y`. Grafana and Tempo can be included with `--with-grafana` and `--with-tempo`. Only releases carrying Hachigan ownership labels are removed.

Customize a local profile without editing Hachigan with `--profile-override path/to/override.yaml` on `--plan`, `--install`, or `--upgrade local-dev`. Start from [the override example](internal/profiles/local-dev.override.example.yaml); the profile API/name/version must match. Override maps merge recursively, while scalars and lists replace defaults. Release/chart identity, namespace, scope, endpoints, optional selection, and removal behavior are fixed by Hachigan. The [small resource preset](internal/profiles/presets/small.yaml) and [7-day metrics retention preset](internal/profiles/presets/retention-7d.yaml) can be used as override files.

Upgrade only Hachigan-managed releases with `go run ./cmd/hachigan --upgrade local-dev [--profile-override path]`. It renders every selected component's server-aware diff through the Helm Diff plugin, displays all diffs, then asks for confirmation. If a release is absent or not Hachigan-owned, or the diff cannot be produced, no upgrade is applied. Accepted upgrades use Helm's atomic rollback behavior on failure. Install also uses atomic Helm changes. Run `make local-smoke` or `./scripts/local-smoke.ps1` in PowerShell for the repeatable read-only k3d smoke; it checks the active cluster and dependencies before tests and does not execute live acceptance actions.

For a connected Grafana instance, set explicit Grafana, Prometheus, and Loki endpoints in the config and provide a Grafana service-account token through `HACHIGAN_GRAFANA_TOKEN`, then run `go run ./cmd/hachigan --provision-dashboards`. Hachigan previews the exact datasource and dashboard UIDs and asks for confirmation. It creates or updates only its reserved datasource UIDs and dashboard UIDs; URLs with embedded credentials or query tokens are rejected. Application detail shows a filtered dashboard link and a Loki Explore link with the namespace, app, and last-hour range.

With the managed local profile installed, enroll a namespace with `go run ./cmd/hachigan --enable-logs-for my-namespace`, review enrollment with `--logs-scope-status`, or disable it with `--disable-logs-for my-namespace`. These commands change only the namespace label `hachigan.dev/logs-enabled=true` (removal disables it), require confirmation, and do not restart workloads. Alloy tails Kubernetes pod logs through the API; namespace enrollment does not configure application metrics or instrumentation. Loki label values such as `namespace` become available in Grafana only after enrolled workloads have emitted logs; the local profile starts with no enrolled namespaces. The local profile's Hachigan-owned Grafana dashboards are versioned in [internal/profiles/dashboards](internal/profiles/dashboards).

The optional Grafana profile provisions Cluster Overview, Service Golden Signals, Workload Resources, and Service Traffic dashboards. Workload Resources uses container CPU, memory, and network counters. Golden Signals needs application-exported HTTP metrics; Service Traffic needs Istio sidecars and scraped Istio telemetry. Empty panels mean the required metrics are unavailable. See the [dashboard assets](internal/profiles/dashboards) and [dashboard authoring skill](docs/skills/add-grafana-dashboard/SKILL.md). Tempo tracing is an optional addition to the local profile: preview or install with `--with-tempo`. The Alloy OTLP receiver accepts gRPC on port 4317 and forwards spans to Tempo. Apply `deploy/local/sample-traces.yaml` to run the supplied OpenTelemetry `telemetrygen` trace workload in `hachigan-demo`; Hachigan then searches Tempo by its `service.name`. Configure `observability.tempoEndpoint` when connecting an external Tempo and run `--provision-dashboards` to add the Hachigan Tempo datasource to Grafana. This demo generates spans; Hachigan does not auto-instrument other applications.

Istio is a separate opt-in sidecar profile: review `--plan istio-sidecar`, install with `--install istio-sidecar`, and remove with `--remove istio-sidecar`. Enroll/status/disable namespaces with `--enable-mesh-for`, `--mesh-scope-status`, and `--disable-mesh-for`; existing pods need a rollout restart to add or remove sidecars. Inspect Istio routing and security objects with `--mesh-inventory`. Mesh request signals are shown separately from application metrics and traces.

See the [permission and data handling guide](docs/permissions-and-data.md) for the Kubernetes access by command/profile, mutation boundaries, sensitive telemetry considerations, local retention and exposure, and cleanup limits.

## Quickstart

Install the grouped local development dependencies from PowerShell. The script reads [the pinned dependency manifest](scripts/local-dependencies.json), installs missing tools through Chocolatey, and installs Helm Diff only after verifying its signing key fingerprint and release signature. Chocolatey may require an Administrator PowerShell window when a package is missing.

```powershell
.\scripts\install-local-deps.ps1
```

Start Docker Desktop, bring up or resume the named k3d cluster, select its context, and apply the demo workloads. This target does not install the observability backends. To start the complete disposable test environment, including Prometheus, Loki, Alloy, Grafana, and Tempo, use `make local-test-env-up`; Hachigan prints the install plan and requires confirmation. If the cluster is already running, use `make local-observability-up` to install the stack without rerunning cluster setup.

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
gitops:
  argocdEndpoint: https://argocd.example.com
  requestTimeout: 5s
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
- `4`: observability
- `up/down` or `j/k`: move selection
- `enter`: open application detail
- In application detail, `x`: rollout restart selected workload
- In application detail, `+` / `-`: scale selected Deployment or StatefulSet up/down
- In application detail, `0`: scale selected Deployment or StatefulSet to zero
- Mutating actions require `y` confirmation; press `n` or `esc` to cancel
- `esc` or `backspace`: return from detail
- `r`: refresh
- `q`: quit

## Development checks

```sh
make test
```

The Makefile points Go at a repo-local `.gocache`, which keeps local and sandboxed test runs reproducible. `make local-smoke` checks Docker, the target context, and Helm Diff before tests, then runs compact read-only CLI checks. It does not perform live acceptance actions.

Measure the local Kubernetes inventory path with `make local-benchmark`. It builds once, checks that `k3d-hachigan` is ready, then reports warm process timings for `--status`. See the [performance review](docs/performance-review.md) for measured results, tradeoffs, and remaining hotspots.
