# Repository guide

## Project

Hachigan is a Go CLI and Bubble Tea terminal UI for Kubernetes inventory and small-cluster observability. It can read Prometheus, Loki, Tempo, Istio, Grafana, and ArgoCD integrations; install a bundled local stack; and perform a limited set of confirmed Kubernetes mutations. It does not automatically instrument applications and does not manage connected backends.

Use [README.md](README.md) for supported workflows, [docs/architecture.md](docs/architecture.md) for layer boundaries, and [docs/roadmap.md](docs/roadmap.md) for goals and acceptance status. Security and live-cluster statements must match evidence recorded in [docs/live-validation.md](docs/live-validation.md).

## Code map

| Path | Responsibility |
| --- | --- |
| `cmd/hachigan` | CLI flags, dependency wiring, command execution, and TUI startup |
| `internal/config` | YAML configuration and environment-backed settings |
| `internal/domain` | Normalized cluster, application, workload, service, and health types |
| `internal/providers` | Kubernetes and external backend API adapters |
| `internal/observability` | Shared metrics, logs, traces, and mesh signal contracts |
| `internal/operations` | Authorization-aware workload operation logic |
| `internal/profiles` | Embedded stack definitions, overrides, presets, and plans |
| `internal/lifecycle` | Helm-backed install, upgrade, and removal of owned releases |
| `internal/setupstatus` | Read-only dependency and endpoint status |
| `internal/orchestrator` | Joins providers into UI-ready views |
| `internal/app` | Application startup and top-level UI integration |
| `internal/tui` | Bubble Tea model, navigation, rendering, and presentation components |
| `deploy/local` | Demo workloads and trace manifests for local validation |
| `scripts` | PowerShell local-cluster, dependency, smoke, and benchmark workflows |
| `docs` | Architecture, validation evidence, roadmap, performance, and security guidance |

## Engineering conventions

- Keep provider-specific API types and query conventions inside their provider packages. Convert results to shared domain or observability types at the boundary.
- Keep infrastructure readiness, application signals, and mesh/routing health distinct. Optional provider failures should not erase valid inventory or other provider results.
- Connected provider resources are read-only. Mutations require a clear target, narrow scope, authorization where applicable, and explicit confirmation.
- Lifecycle operations may affect only releases verified as Hachigan-owned. Profile plans must remain deterministic and show scope, chart source/version, expected resources, security settings, and cleanup behavior.
- Log enrollment is explicit and reversible. Do not imply that enrollment adds application instrumentation or that an opt-in label narrows Alloy's Kubernetes permissions.
- Validate URLs and protect credentials. Never add secrets to checked-in config, generated plans, logs, or test fixtures.
- Keep tests next to the package they cover. Prefer focused regression tests for security boundaries, scope, and failure behavior.
- Update the nearest README or docs when a user-visible command, profile behavior, permission requirement, or validation status changes.
- Keep this root file and nested `AGENTS.md` files current as the codebase structure, package responsibilities, conventions, commands, or safety boundaries change. Update the root code map and structure when paths move; update the nearest scoped guide in the same change.
- Grafana dashboards in `internal/profiles/dashboards` are automatically bundled with every Hachigan-managed Grafana profile. Follow the [dashboard skill](docs/skills/add-grafana-dashboard/SKILL.md), and state each dashboard's data-source and instrumentation requirements.

## Build and verification

- Go module: `github.com/hachigan/hachigan`, Go 1.26.
- Format Go changes with `gofmt` (or `go fmt ./...`).
- Run a focused package check first, then `go test ./...` for code changes.
- `make local-smoke` / `scripts/local-smoke.ps1` is a read-only local environment gate. Live acceptance actions require the documented disposable `k3d-hachigan` cluster and must be recorded in `docs/live-validation.md`.
- `make local-cluster-up` starts the disposable cluster and demo workloads; `make local-observability-up` installs the confirmed Hachigan stack, and `make local-test-env-up` runs both. Keep these mutating setup targets distinct from read-only smoke checks.
- `make local-cluster-down` deletes that named cluster; inspect the target before using it.
- `make lint` is currently a placeholder, not a working linter.

## Repository structure

```text
.
├── cmd/hachigan/                 executable entry point
├── deploy/local/                 sample Kubernetes manifests
├── docs/                         design, roadmap, and evidence
│   └── skills/                   repository workflows for specialized changes
├── internal/
│   ├── app/ config/ domain/
│   ├── gitops/ httpsecurity/
│   ├── lifecycle/ observability/ operations/
│   ├── orchestrator/ profiles/ setupstatus/
│   │                    └── dashboards/ embedded Grafana assets
│   ├── providers/
│   │   ├── argocd/ grafana/ istio/ kubernetes/
│   │   └── loki/ prometheus/ tempo/
│   └── tui/{components,screens,state}/
├── scripts/                      PowerShell developer workflows
├── README.md                     user workflows and quickstart
├── hachigan.example.yaml         configuration example
├── go.mod / go.sum               Go module and dependency lock data
└── Makefile                      build and local workflow targets
```
