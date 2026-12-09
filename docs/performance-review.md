# Performance review

## Scope and tradeoffs

The startup improvement changes when telemetry is fetched, not which signals the application can show. Overview, Applications, and Cluster now wait for Kubernetes inventory only. The first visit to Observability triggers its provider queries; returning to another screen does not cancel that request. This moves waiting off the default path, so first-visit Observability can still take time.

The inventory snapshot keeps namespace-scoped API reads and uses the same four resource types. It now lists each type once, then reuses those objects to derive workloads, services, and logical applications. Up to eight namespaces are processed at a time, with four independent list calls per namespace (maximum 32 in flight). This increases short-lived API request concurrency but does not widen namespace scope or require additional RBAC. Large or rate-limited clusters may prefer a lower concurrency cap; the current local test does not represent shared API-server load.

## Local measurement

Measured against the disposable `k3d-hachigan` cluster with `go run -buildvcs=false ./cmd/hachigan --status`, using the same repository-local Go cache:

| Version | Samples (seconds) | Median |
| --- | --- | ---: |
| Before inventory reuse/concurrency | 1.592, 2.226, 2.676 | 2.226 |
| After | 2.531, 1.360, 0.515, 0.519, 0.629 | 0.629 |

The median fell by about 3.5×. The first optimized sample was an outlier. After the final code change, a five-sample executable run measured 72.5–74.1 ms with a 73.3 ms median. The documented `make local-benchmark` default (one warmup, seven samples) measured 66.0–84.1 ms with a 68.2 ms median. These exclude Go compilation and measure process startup plus the Kubernetes inventory/status path; neither covers provider telemetry or large-cluster behavior.

## Current performance profile

### Improved

- Initial TUI load no longer blocks on optional metrics, logs, traces, or mesh queries.
- A cluster snapshot now performs one namespace list and four resource-list calls per namespace, rather than separately listing workloads, services, and application inputs. For the six namespaces in this local cluster, this is 25 list operations instead of 49, with the remaining calls bounded in parallel. A namespace read error cancels pending reads.
- Observability rows are computed with at most eight applications in flight and preserve input ordering.

### Remaining hotspots

1. **Application detail repeats cluster scans.** `ApplicationDetail` separately calls Applications, Workloads, and Services, each of which enumerates namespaces and lists overlapping objects. Reusing one `Snapshot` would avoid those repeated API reads. Rollout status also makes one API request per linked workload.
2. **Prometheus profile selection repeats queries.** A detail query can issue up to ten sequential Prometheus requests per application: profile probes followed by metric queries. The first Observability visit can multiply this by the number of applications.
3. **Loki fallback queries are sequential.** An empty result can lead to four selector variants per application. The alternatives should be profiled against actual Alloy labels before reducing them; selector coverage affects correctness.
4. **Refreshes always rescan.** Periodic and manual refreshes repeat the full inventory. There is no snapshot cache, single-flight refresh guard, or stale-while-refresh display. Slow API calls can overlap refresh intervals; Kubernetes reads also have no app-level context deadline.
5. **Responses have no explicit body-size ceiling.** Provider JSON is decoded directly from HTTP bodies. Query row limits help but do not bound malformed or unexpectedly large backend responses.
6. **No representative scale test exists.** The current live measurement uses a small six-namespace local cluster. CPU, memory, API request rate, and behavior at tens or hundreds of namespaces have not been measured.

## Validation record

- `go test ./...`: passed after the inventory and UI changes.
- `go test -race ./internal/providers/kubernetes ./internal/orchestrator ./internal/lifecycle ./internal/tui ./internal/tui/screens`: passed.
- `go vet ./...`: reports two existing naming-convention diagnostics because `WriteTo` methods do not use the conventional `(int64, error)` signature: `internal/profiles/profiles.go` and `internal/lifecycle/manager.go`.
- Interactive local TUI check: initial Overview rendered from cluster inventory; pressing `4` loaded the Observability screen on demand.
- `make local-benchmark`: added as a repeatable local timing check. It verifies the active `k3d-hachigan` context and ready nodes, builds outside the timed section, performs one warmup by default, and reports sample/median/min/max timings.

## Recommended order

1. Reuse one cluster snapshot for application detail, then measure the enter-to-detail path.
2. Add endpoint-query timing and request-count diagnostics around Prometheus, Loki, Tempo, and Istio. Use these to reduce duplicate probes without changing metric or label semantics.
3. Add cancellation/deadlines and prevent overlapping refreshes; then measure periodic and manual refresh under a delayed API.
4. Set response-size limits and add representative small/medium synthetic inventory benchmarks. Tune namespace concurrency with API request rate and tail latency, not latency alone.
