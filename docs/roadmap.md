# Hachigan goals and next steps

## App goal

Hachigan is a lightweight Kubernetes observability companion for local and small project clusters. It should help a developer:

1. **Understand the cluster:** see the active context, namespaces, services, workloads, and readiness in one terminal interface.
2. **Get useful signals quickly:** connect to or set up metrics and logs, then see what is available for a selected application. Missing instrumentation or unavailable providers should be clear.
3. **Control collection scope:** opt namespaces into log collection and optional Istio sidecar telemetry, with visible impact and a clear way to undo the change.
4. **Move from symptom to detail:** inspect bounded metrics, logs, traces, and mesh signals together, and open filtered Grafana views when deeper exploration helps.
5. **Keep changes reviewable:** preview target context, resources, and cleanup before lifecycle changes. Hachigan manages only its own releases; connected systems remain read-only.

Keep three health dimensions distinct as coverage grows: **infrastructure health** describes Kubernetes workload readiness, **operational health** describes available application behavior signals, and **traffic health** describes routing and policy behavior. Istio or other mesh configuration should be the source of truth for route inventory; runtime traffic metrics can enrich that view but should not be required to display configured routes. Missing telemetry must not hide infrastructure or route configuration.

Hachigan complements Kubernetes, Prometheus, Loki, Tempo, Istio, and Grafana. It does not replace Grafana, automatically instrument applications, or promise production-grade stack management.

## What works today

- Kubernetes inventory, application grouping, readiness, and confirmed workload restart/scale actions.
- Optional Prometheus, Loki, Tempo, Istio, and ArgoCD data, with service-level troubleshooting in the TUI.
- Read-only setup status; versioned local and Istio profile plans; confirmed managed install/removal; namespace enrollment; Grafana links and dashboard provisioning.
- Versioned local profile overrides and presets, plus ownership-checked, diff-reviewed atomic upgrades.

See the [README](../README.md) for current commands and the [architecture notes](architecture.md) for implementation boundaries.

## Pending validation

These are acceptance checks for the existing product, not promises of new features. Run them on the documented k3d cluster when Docker and the cluster are available.

1. **Validate connect-existing:** configure an external or independently managed Prometheus and Loki; confirm Hachigan reports reachability and query results without changing or adopting their resources.
2. **Walk through troubleshooting:** run the demo with endpoints configured; inspect an application in the TUI and confirm readiness, missing/present signals, and selectors are understandable.
3. **Check Grafana links:** open the generated dashboard and Explore URLs; confirm namespace, app, and time range arrive in useful filtered views. Follow one demo trace link if Grafana/Tempo are enabled.
4. **Recheck the local profile:** render the pinned charts, record resource use, validate retention/resource presets, and exercise an upgrade diff and rollback on k3d.

The automated test suite and read-only CLI smoke sequence pass. Docker, `k3d-hachigan`, and signed Helm Diff are available in the elevated local shell. Bundled integration and rollback checks have live evidence. External-provider read-only behavior, interactive UI inspection, and cross-namespace log isolation remain open. Do not describe the profile as validated for shared environments.

## Immediate execution plan: security and validation

Keep this section as the source of truth for the current work. Track each item with `TODO`, `IN PROGRESS`, `BLOCKED`, or `DONE`; add a date and short evidence note when changing status. A completed source change does not complete its corresponding live acceptance check.

### Fast feedback loop

- **Every code change:** run the narrow package test first (`go test ./internal/<package>`), then `go test ./...` before marking the change ready.
- **Docs or profile-plan changes:** run the relevant profile/config tests and the matching read-only CLI command (`--plan ...`); capture the output as review evidence.
- **Local smoke:** run `./scripts/local-smoke.ps1` (PowerShell) or `make local-smoke` (Unix). This is a repeatable read-only gate, not proof of live installation, log isolation, or rollback.
- **Live acceptance:** use the k3d checklist below only after Docker, an active `k3d-hachigan` context, and Helm Diff are available. Record command, result, and any cleanup in the checklist. Keep credentials out of the repository and test output.

### Work branches

1. **A — Security baseline: DONE (source-level).** Provider URLs are validated as clean HTTP(S) endpoints, redirects are not followed, bearer-token endpoints require HTTPS unless loopback, ArgoCD YAML tokens are rejected, and local Loki/OTLP exposure is called out in plans. Focused and full tests pass. Live cluster isolation remains Branch B/C work.
2. **B — Collection isolation: DONE (source and k3d validation, 2026-12-13).** Alloy's opt-in filter keeps only the exact `true` label; the pinned chart now grants only cluster-wide get/list/watch for pods, pods/log, and namespaces. A profile regression test, chart render/server dry-run, effective RBAC review, and two-namespace Loki marker check pass. Enrollment was removed afterward. See [live-validation.md](live-validation.md).
3. **C — Live validation: IN PROGRESS.** Independent Prometheus/Loki read-only checks, bundled backend queries, demo enrollment and cross-namespace isolation, Grafana datasource/dashboard/Explore HTTP routes, Tempo trace search, profile upgrades, presets, resource sampling, and dashboard visual review have evidence. Remaining checks are browser verification of Hachigan-generated Explore links and Hachigan-owned release removal/cluster-scope cleanup. See [live-validation.md](live-validation.md).
4. **D — Permission and data handling guide: DONE (source-level, 2026-12-13).** Published [the permission and data handling guide](permissions-and-data.md) with command/profile access, mutation boundaries, log and trace sensitivity, retention, local endpoint exposure, and cleanup limitations.

### Completion criteria

- **A complete:** focused regression tests cover malformed, credential-bearing, and redirecting URLs; YAML token behavior is explicit and documented; local insecure settings are visible in the plan; `go test ./...` passes.
- **B complete:** rendered profile and effective RBAC are reviewed; an isolated namespace test demonstrates that unenrolled logs never reach Loki; enrollment and removal behavior are recorded.
- **C complete:** each pending validation item above has a recorded result, including any unavailable optional integration. Upgrade and rollback evidence is from the documented k3d cluster.
- **D complete:** docs identify required Kubernetes permissions, external endpoint security expectations, collected data, and retention boundaries without implying shared-cluster or production validation.

### Progress log

| Date | Branch | Status | Evidence / blocker |
| --- | --- | --- | --- |
| 2026-12-08 | A | DONE | Focused provider/config/profile tests and `go test ./...` pass; local smoke passes its read-only checks. |
| 2026-12-08 | B | TODO | Alloy uses cluster-wide pod discovery and label filtering; live isolation check awaits cluster. |
| 2026-12-08 | C | IN PROGRESS | GnuPG/Helm Diff installed and signature verified. Live Grafana resource diff and apply succeeded; diff caught/fixed optional profile config omission before changes. Controlled invalid-image upgrade rolled back successfully. External-provider, interactive UI, and two-namespace isolation checks remain. |
| 2026-12-08 | D | TODO | Permission and data handling guidance not yet consolidated. |
| 2026-12-13 | B | DONE | Restricted Alloy to core namespaces/pods/pods-log get/list/watch; profile test, pinned-chart render, Kubernetes server dry-run, effective RBAC authorization checks, positive enrolled marker and negative unenrolled marker in Loki all pass. Disabled enrollment and removed temporary test namespaces. |
| 2026-12-13 | D | DONE | Added command/profile permission matrix, external endpoint expectations, log/trace sensitivity, local retention/exposure, and cleanup boundaries in [permissions-and-data.md](permissions-and-data.md). |
| 2026-12-13 | B | DONE | Added filter and exact-RBAC regression tests; rendered and server-dry-ran Alloy 1.15.0. Effective role permits pods, pods/log, and namespaces get/list/watch; authorization checks confirm pod/log access yes, Secret and Node access no. Loki returned the enrolled marker and zero streams for the unenrolled marker after the narrowed upgrade. |
| 2026-12-13 | C | IN PROGRESS | Started fresh k3d-hachigan with `make local-cluster-up`; `make local-smoke` passes. Separate temporary Prometheus/Loki endpoints returned successful read/query checks without Hachigan release or ownership changes. Grafana health, datasources, dashboards and filtered Explore routes returned expected results; Tempo search found four demo traces. Added a step-by-step visual dashboard checklist. Current cleanup/visual retry is blocked because Docker Desktop's engine pipe denies access and the Kubernetes API is unreachable; no mutation was attempted. |
| 2026-12-13 | C | IN PROGRESS | After the workstation restart, found the named k3d cluster had no observability Helm releases; `make local-cluster-up` only starts the cluster/demo. Added separate `local-observability-up` and combined `local-test-env-up` targets, then installed all five managed releases. Grafana API lists all four Hachigan dashboards. User visually reviewed the dashboards; Logs Drilldown initially lacked data because `hachigan-demo` was not opted into Alloy collection. Enabled only that namespace and verified namespace/app labels and five entries through both Loki selectors. Remaining: browser-check Hachigan-generated Explore links and managed-release cleanup/cluster-scope inventory. |

## Product critique and improvement plan

This assessment is based on a source and documentation review, not a live-cluster deployment or penetration test. Hachigan is currently strongest as a local and small-cluster troubleshooting companion for developers who already use a terminal, kubeconfig, Helm, and the supported backend conventions. It is not yet a general plug-in that can reliably provide application observability for any Kubernetes project.

### Current assessment

- **Ease of use:** The TUI, setup status report, dry-run plans, confirmations, and Grafana links make the workflow legible. The overall path still spans several commands, config choices, environment variables, and prerequisites. There is no guided connect-or-install flow or automatic port-forward management.
- **Installation and integration:** Hachigan runs as a local CLI using the user's kubeconfig. The local stack is Helm-managed and optimized for disposable development clusters. Existing backends can be queried without adoption, but the user must configure their endpoints and provide compatible network access. There is no in-cluster Hachigan controller or generic extension/plugin interface.
- **Coverage:** Kubernetes workload readiness, CPU and memory, selected HTTP rate/error/latency metrics, bounded log results, optional Tempo traces, Istio request signals, and ArgoCD metadata make a useful starter set. Metrics depend on a small hardcoded set of metric names and labels. Log collection does not instrument applications; traces require an OTLP-producing app or the demo generator. Missing signals are therefore normal for an uninstrumented project.
- **Security:** Confirmations, ownership checks, read-only treatment of connected resources, and explicit namespace enrollment are good foundations. The local profile and backend access still need a documented least-privilege model and more secure defaults before use against shared or sensitive clusters.
- **Efficiency:** Startup inventory reuses each namespace's resource reads, runs with bounded concurrency, and no longer waits for telemetry. The local k3d `--status` median improved from 2.23s to 0.63s (about 3.5×); a warmed executable benchmark currently measures about 68ms. Application detail still rescans overlapping resources, Prometheus repeats profile probes, and shared-cluster/API-server behavior has not been measured. See the [performance review](performance-review.md).

### Security review findings

These are source-review findings and hardening priorities, not claims of a completed exploit or a formal security audit.

1. **High priority — cluster-wide Alloy discovery and log access.** The local profile gives Alloy a ClusterRole/ClusterRoleBinding and discovers pod metadata cluster-wide, then filters logs to namespaces labeled `hachigan.dev/logs-enabled=true`. The filter limits intended ingestion, but the collector still has broad discovery/read permissions and a configuration error or compromise could expose more metadata or logs. Prefer namespace-scoped Roles/RoleBindings and per-namespace discovery where practical; otherwise document the exact verbs/resources, enforce the opt-in filter at collection, and test that unselected namespaces never reach Loki.
2. **High priority — unauthenticated local Loki.** The bundled Loki profile sets `auth_enabled: false` and exposes a service endpoint. This is acceptable only for a tightly scoped disposable local profile. Add an explicit warning to the plan, bind access to trusted cluster networks, and provide authenticated/TLS settings before recommending shared clusters. Verify NetworkPolicy support in the profile.
3. **High priority — insecure OTLP export.** The optional Alloy-to-Tempo exporter sets `tls.insecure: true`. It is an in-cluster local-development shortcut; use TLS verification and configurable trust material for non-local profiles, and make the insecure mode explicit in the rendered plan.
4. **High priority — endpoint validation, TLS, and redirects.** Provider clients accept configured URLs with limited or inconsistent validation and use ordinary HTTP clients. Add scheme/host validation, reject URL userinfo and query credentials, require HTTPS for remote authenticated endpoints, and define redirect behavior that does not forward credentials or send queries to an unexpected host. Add tests for redirects, malformed URLs, credential-bearing URLs, and HTTPS verification. This review did not verify a cross-host credential leak; treat it as a risk to close and test.
5. **High priority — secret in checked-in config.** ArgoCD tokens are accepted in YAML as well as `HACHIGAN_ARGOCD_TOKEN`. The README advises against checked-in credentials, but the application neither rejects nor warns about a token in a config file. Prefer environment variables or an OS credential store for every provider; redact secrets from diagnostics and never include them in generated links.
6. **Medium priority — broad permissions in local and Istio profiles.** Prometheus discovery, Alloy, namespace enrollment, profile lifecycle, and Istio CRD/control-plane installation require materially different privileges. Publish a permission matrix by command/profile, add a preflight that reports required and granted permissions, and separate read-only inspection from namespace mutation and cluster-admin-like installation. Clearly warn that Istio CRDs and some cluster-scoped resources can remain after Helm removal.
7. **Medium priority — log data exposure and retention.** Opt-in logs can contain credentials, personal data, or other sensitive payloads. The local profile uses disposable local storage, but there is no documented redaction policy or general retention/authorization guidance for external Loki. Document collection contents, likely sensitive data, retention boundaries, and least-privilege access; consider configurable drop/redaction rules before forwarding.
8. **Medium priority — CLI output and temporary Helm values.** Helm output and diffs are printed to the terminal, and lifecycle code writes generated values to temporary files. The built-in profile currently contains no user secrets, but future secret-bearing values could leak via output, process diagnostics, or temporary-file permissions. Keep credentials out of chart values, use restrictive temp-file permissions, scrub errors where necessary, and test cleanup on failure and interruption.
9. **Medium priority — profile supply-chain and upgrade review.** Chart versions are pinned, which helps reproducibility, but chart repositories are remote and chart provenance/digests are not verified. Add provenance or digest verification where supported, record the chart source in plans, and retain rendered diffs as the review boundary. Do not allow user-controlled override values to change release identity, repository, chart, namespace, or scope.
10. **Medium priority — authorization and mutation boundary.** Workload actions do a Kubernetes SelfSubjectAccessReview before patch/scale and require UI confirmation. Namespace labels and lifecycle actions are also mutating operations. Keep target context/namespace/resource visible immediately before mutation, use narrow per-resource permissions, and test that denial, stale targets, context changes, and API errors fail closed.

### Recommended order of work

1. **Define safe integration contracts:** document supported metric names/labels, log labels, trace resource attributes, backend auth/TLS support, and required Kubernetes permissions. Add a read-only compatibility report that identifies which capabilities are queryable without doing expensive per-app probes.
2. **Close security gaps:** secure Alloy permissions and namespace filtering; make local Loki exposure explicit; replace insecure OTLP defaults outside local development; validate endpoints and redirects; move all credentials out of YAML; publish command/profile permission requirements.
3. **Make first-run setup guided:** provide a short connect-existing workflow and a local-install workflow, explain each required endpoint and permission, detect prerequisites, and offer managed port-forwards with clear stop behavior.
4. **Make signals adaptable:** support user-defined Prometheus query profiles and selectors, allow workload/pod label mapping, and make signal availability and query failures visible per capability. Add guidance for OpenTelemetry SDK/Collector instrumentation without promising automatic instrumentation.
5. **Measure and reduce cost:** follow the [performance review](performance-review.md): reuse the snapshot for application detail; reduce duplicate Prometheus profile probes and unnecessary Loki selector fallbacks; prevent overlapping slow refreshes with cancellation and deadlines; cap backend response bodies; then measure API request rate, latency, CPU, and memory on representative small and medium clusters.
6. **Validate the intended audience:** complete the pending k3d checks, run a least-privileged RBAC profile, test unselected namespace isolation, verify Grafana links, and record CPU/memory/network/storage use. Keep shared-cluster and production claims out of the docs until these checks pass.

### Scope recommendation

Keep the near-term promise focused on **local and small project clusters**, with clear support matrices for Kubernetes inventory, backend integrations, and profile installation. Treat arbitrary-cluster, shared-environment, multi-tenant, and production-grade operation as later goals that require authentication, TLS, RBAC isolation, retention controls, and operational testing first.

## Future work

- Add another local cluster type only when a real project needs it and the k3d workflow is repeatable.
- Improve guided setup and port-forward handling if the CLI/TUI workflow proves cumbersome in use.
- Consider richer service-level enrollment or ArgoCD actions only after a concrete use case and safe review/rollback behavior are defined. Any future ArgoCD mutation needs ArgoCD-specific authorization, explicit target/revision/options confirmation, and truthful reporting of asynchronous completion; Kubernetes RBAC checks do not authorize ArgoCD actions.

Production HA, external object storage, multi-tenant controls, generic Helm management, automatic language instrumentation, and broad alert administration are outside the current goals.
