# Live validation record

Use this checklist only against the documented disposable `k3d-hachigan` cluster. Do not paste credentials or log payloads into this file. Record sanitized evidence; unit tests do not replace live acceptance.

## Prerequisites

- [x] Docker engine responds in elevated local shell.
- [x] Active context is `k3d-hachigan`; cluster API works and both nodes are Ready.
- [ ] Helm 4.1.4 works; signed Helm Diff plugin is still missing.
- [x] `scripts/local-smoke.ps1` completes tests and read-only CLI plans. Ordinary sandbox cannot reach Docker/Kubernetes, while elevated preflight confirms the runtime.
- [x] Pre-install inventory showed no conflicting Hachigan releases.

## Existing provider compatibility

- [ ] Configure independently managed Prometheus and Loki endpoints and confirm Hachigan queries them without adopting or mutating their resources.
- [x] Against bundled local Prometheus/Loki, status checks reported reachable and both query paths returned success. Grafana and Tempo were reachable too.

## Troubleshooting and log enrollment

- [x] Applied the demo workloads; `demo-api` has 2/2 replicas available.
- [x] Enrolled only `hachigan-demo`; 10 generated requests appeared in Loki.
- [x] Disabled enrollment afterward and confirmed the namespace label was absent. Cross-namespace negative isolation remains open because a second namespace was not exercised.

## Grafana and traces

- [x] Provisioned Grafana dashboards and datasource UIDs for Prometheus, Loki, and Tempo.
- [x] Validated dashboard and Loki/Tempo Explore URL routes through Grafana's API. Namespace/app/service filters were present and routes returned HTTP 200; interactive browser inspection remains open.
- [x] Applied `deploy/local/sample-traces.yaml`; Tempo search returned traces for `demo-api` in `hachigan-demo`.

## Profile, resources, and rollback

- [x] Reviewed the full local-dev plan and installed pinned local charts in the disposable cluster.
- [x] One replica per backend was Ready. Tempo retention is 24h; Prometheus retention is 15d with persistence disabled. Loki auth is disabled and retention deletion is off in this local-only profile.
- [x] Fixed a chart-default mismatch: Prometheus Pushgateway was enabled despite the umbrella value. The profile now explicitly disables `prometheus-pushgateway.enabled`; its service is absent after upgrade.
- [ ] Capture and review Helm Diff for a harmless override, then perform a controlled failed upgrade and confirm atomic rollback.
- [ ] Remove only Hachigan-owned releases and inspect remaining cluster-scoped resources before cluster teardown.

## Environment record

Checked 2026-12-08. Docker and Kubernetes access are denied in the ordinary sandbox but work in the elevated local shell; the local smoke script still passes tests and read-only plans in the ordinary shell and clearly marks live prerequisites blocked there. Elevated checks show Docker reachable, `k3d-hachigan` active, and both nodes Ready. Prometheus, Loki, Alloy, Grafana, and Tempo releases are deployed with Ready pods. The full local profile is not a shared-environment validation.

The grouped dependency installer pins local tools and verifies the Helm Diff signing key. Installing GnuPG through Chocolatey failed because the current process lacks Windows Administrator rights to Chocolatey's package directory. Run `scripts/install-local-deps.ps1` from an actual Administrator PowerShell window to complete this prerequisite. Helm Diff, external-provider read-only validation, interactive UI inspection, two-namespace isolation, and upgrade diff/rollback remain open.
