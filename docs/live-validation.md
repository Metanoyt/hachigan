# Live validation record

Use this checklist only against the documented disposable `k3d-hachigan` cluster. Do not paste credentials or log payloads into this file. Record sanitized evidence; unit tests do not replace live acceptance.

## Prerequisites

- [X] Docker engine responds in elevated local shell.
- [X] Active context is `k3d-hachigan`; cluster API works and both nodes are Ready.
- [X] Helm 4.1.4 works; Helm Diff 3.15.15 installed after its signing key and release signature were verified.
- [X] `scripts/local-smoke.ps1` completes tests and read-only CLI plans. Ordinary sandbox cannot reach Docker/Kubernetes, while elevated preflight confirms the runtime.
- [X] Pre-install inventory showed no conflicting Hachigan releases.

## Existing provider compatibility

- [X] Against separate, manually created Prometheus and Loki workloads in `external-observability`, configured separate localhost endpoints and confirmed both status and query paths succeeded. Hachigan's managed Helm release revisions remained unchanged and the external namespace had no Hachigan ownership labels; temporary workloads were deleted afterward.
- [X] Against bundled local Prometheus/Loki, status checks reported reachable and both query paths returned success. Grafana and Tempo were reachable too.

## Troubleshooting and log enrollment

- [X] Applied the demo workloads; `demo-api` has 2/2 replicas available.
- [X] Enrolled only `hachigan-demo`; generated demo requests appeared in Loki.
- [X] In a two-namespace marker test, the enrolled pod's marker appeared in Loki while an unenrolled namespace returned zero streams. Repeated after Alloy RBAC was narrowed.
- [X] Disabled enrollment afterward and confirmed the namespace label was absent. Removed the temporary marker pods and test namespace.

## Grafana and traces

- [X] Provisioned Grafana dashboards and datasource UIDs for Prometheus, Loki, and Tempo.
- [X] Verified the installed Hachigan dashboard UIDs and Prometheus/Loki/Tempo datasource UIDs through Grafana's API. Filtered dashboard and Loki/Tempo Explore routes returned HTTP 200; interactive visual inspection remains open.
- [X] Applied `deploy/local/sample-traces.yaml`; Tempo search returned traces for `demo-api` in `hachigan-demo`.

### Visual Grafana acceptance checklist

Use this checklist after dashboard assets change or Grafana is upgraded. Open `http://localhost:3000` while forwarding the Grafana service, sign in using the local profile credentials, and inspect each dashboard:

- [X] **Cluster Overview:** dashboard loads; Prometheus target count and Kubernetes pod phase panels render without query errors.
- [X] **Workload Resources:** select namespace `hachigan-demo` and pod prefix `demo-api`; CPU and memory panels show the demo replicas. Network panels render if the bundled Prometheus exposes those counters. Confirm legends distinguish workload totals and pods.
- [X] **Service Golden Signals:** namespace/app selectors load; empty request/error/latency panels have no query errors and the note explains that the demo does not export the required HTTP metrics.
- [X] **Service Traffic:** destination namespace selector loads; because this local profile does not install/enroll Istio, the panels explain why they are empty. Istio request-rate, p95 duration, error, and service-pair rendering requires a separate mesh-enabled check.
- [X] **Loki Logs Drilldown:** after opting `hachigan-demo` into collection, the `namespace` label is available and filtering it to `hachigan-demo` shows logs. A namespace plus `app=demo` Loki query also returns the demo request entries.
- [ ] **Hachigan-generated Explore links:** from application detail, open dashboard and Loki Explore links; confirm namespace, app, and last-hour time range are preserved. If Tempo is configured, confirm a demo trace link opens the expected trace.
- [X] User visual review reports dashboard titles, panel labels, units, legends, and explanatory text are readable at the normal browser size, with no reported overlap or clipping.

- [X] Record: Grafana 13.3.0. User reports all dashboards render/read well; the Logs Drilldown namespace filter and demo rows were then observed in the browser. `namespace=hachigan-demo` and `namespace=hachigan-demo,app=demo` each returned five demo entries from Loki.

## Profile, resources, and rollback

- [X] Reviewed the full local-dev plan and installed pinned local charts in the disposable cluster.
- [X] One replica per backend was Ready. Tempo retention is 24h; Prometheus retention is 15d with persistence disabled. Loki auth is disabled and retention deletion is off in this local-only profile.
- [X] Fixed a chart-default mismatch: Prometheus Pushgateway was enabled despite the umbrella value. The profile now explicitly disables `prometheus-pushgateway.enabled`; its service is absent after upgrade.
- [X] Captured and reviewed Helm Diff for a harmless Grafana resource override. Review caught and prevented an optional-component rendering bug that would have removed dashboards and the Tempo datasource; the upgrade path now selects all optional releases before generating their configuration.
- [X] Applied the reviewed resource request (Grafana 100m CPU / 256Mi memory) and verified Grafana Ready with both dashboards and the Tempo datasource retained.
- [X] Applied an intentionally invalid Grafana image tag. The new pod reached `ImagePullBackOff`; Helm marked revision 4 failed and rolled back to revision 3 (new deployed revision 5). The old Grafana pod returned Ready. No invalid image value remained.
- [ ] Remove only Hachigan-owned releases and inspect remaining cluster-scoped resources before cluster teardown.
- [ ] After uninstall, verify no Hachigan-owned releases or namespaced resources remain; inspect cluster-scoped RBAC and CRDs, documenting any intentional residue before deciding whether the disposable cluster can be deleted.
- [X] On 2026-12-13, rendered pinned Alloy 1.15.0 with the profile's RBAC values and server-side dry-run accepted the generated resources. Helm Diff showed only the intended Alloy ClusterRole reduction plus a Grafana deployment checksum refresh; the confirmed upgrade deployed successfully.
- [X] Effective Alloy ClusterRole now grants only core `namespaces`, `pods`, and `pods/log` get/list/watch. `kubectl auth can-i` confirmed pod discovery/log access and denied Secret and Node access.
- [X] Resource sample on the two-node local k3d cluster: agent 70m CPU / 1912Mi memory; server 119m / 1347Mi. Backend pods ranged from Alloy 3m / 62Mi to Grafana 20m / 277Mi, with Prometheus 11m / 311Mi, Loki 5m / 141Mi, and Tempo 5m / 110Mi. These are point-in-time local observations, not capacity benchmarks.
- [X] Read-only plans showed the 7-day Prometheus retention preset and the small preset's 100m CPU / 256Mi requests for Prometheus and Loki.

## Environment record

Checked 2026-12-08. Docker and Kubernetes access are denied in the ordinary sandbox but work in the elevated local shell; the local smoke script still passes tests and read-only plans in the ordinary shell and clearly marks live prerequisites blocked there. Elevated checks show Docker reachable, `k3d-hachigan` active, and both nodes Ready. Prometheus, Loki, Alloy, Grafana, and Tempo releases are deployed with Ready pods. The full local profile is not a shared-environment validation.

The grouped dependency installer pins local tools and verifies the Helm Diff signing key. GnuPG is now installed (2.5.21); it was not on the restricted shell PATH, so the installer was run with its installed binary path added for that process. Helm Diff 3.15.15 installed after key fingerprint and release signature verification. Helm 4.1.4 reports `--atomic` deprecated in favor of `--rollback-on-failure`; Hachigan now uses the Helm 4 flag and its lifecycle regression test checks it.

## Local validation refresh — 2026-12-13

- Started Docker Desktop and created the documented cluster/context with `make local-cluster-up`; both k3d nodes became Ready. `make local-smoke` passed tests, build, status, local-dev and Istio plans, and all live prerequisites.
- Installed local-dev, then selected Grafana and Tempo; all five Hachigan-managed releases reached deployed status and all profile pods became Ready.
- Hachigan `--status` reported the bundled Prometheus and Loki reachable/queryable. Separate temporary Prometheus and Loki deployments also passed the status/query checks; their Hachigan release revisions did not change.
- Alloy filtered an enrolled marker into Loki and kept an unenrolled namespace marker out. Namespace enrollment was removed and the test namespaces were deleted.
- With a temporary config pointing to the local Prometheus/Loki/Grafana/Tempo endpoints, the TUI showed the demo application's 2/2 deployment readiness and unavailable signals, and showed recent traces for the telemetrygen application. No workload mutation was invoked.
- Grafana returned both dashboard UIDs, the three expected datasource UIDs, and HTTP 200 for dashboard, Loki Explore, and Tempo Explore routes. Tempo search returned four traces for `hachigan-tracegen` in `hachigan-demo`.
- At the end of that validation run, the local profile remained installed for continued developer testing. The temporary external-backend and isolation-test namespaces were removed; `hachigan-demo` was not enrolled at that time. The short-lived kubectl port-forwards were stopped.

- For Grafana visual review, `hachigan-demo` was explicitly enrolled with `--enable-logs-for`; five harmless HTTP requests to the demo API appeared in Loki under `namespace="hachigan-demo"` and `app="demo"`. Loki label discovery returned both labels, and the namespace-filtered and namespace-plus-app-filtered queries each returned five entries. The namespace remains enrolled for continued local visual testing; use `--disable-logs-for hachigan-demo` to stop collection.

## Remaining live checks — 2026-12-13

- [X] Grafana dashboard visual review: user reports the dashboards render/read well; Loki Logs Drilldown was then verified with a namespace filter and demo log entries after enrollment.
- [ ] Verify the links generated from Hachigan application detail preserve namespace/app/time filters in the browser.
- [ ] Hachigan-owned local-dev release removal and post-removal inventory of namespaced and cluster-scoped resources.

- An earlier retry under the restricted process could not access Docker Desktop's `dockerDesktopLinuxEngine` pipe or the Kubernetes API; no cluster mutation was attempted during that retry. Once Docker/Kubernetes access was available, the stack was installed and `hachigan-demo` was enrolled for this visual log check. The profile is currently installed, and log collection is currently enabled only for `hachigan-demo`.
