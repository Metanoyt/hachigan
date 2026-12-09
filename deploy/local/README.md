# Local k3d demo

The supported demo cluster is `k3d-hachigan`. Local developer tools are grouped in [`scripts/local-dependencies.json`](../../scripts/local-dependencies.json) and installed with [`scripts/install-local-deps.ps1`](../../scripts/install-local-deps.ps1). This package includes Go, Docker Desktop, k3d, kubectl, Helm, GnuPG, and a signature-verified Helm Diff plugin. Remote environments should provision the runtime and tools through their own image or CI setup; the Hachigan observability components themselves are installed from the versioned Helm profiles.

```sh
make local-deps-install     # install missing local tools and verified Helm Diff
make local-cluster-up       # start Docker Desktop, create/resume the cluster, and apply samples
make run                    # start Hachigan
make local-sample-apply     # reapply sample workloads
make local-cluster-down     # delete the demo cluster
```

The cluster bootstrap does not install observability components. Review and install the optional local stack with `go run ./cmd/hachigan --plan local-dev` and `--install local-dev`; Grafana and Tempo can be selected with `--with-grafana` and `--with-tempo`. The dependency package checks Docker and the `k3d-hachigan` context before cluster tests; it does not silently add application components to another environment. See the [root README](../../README.md) for setup, enrollment, and customization commands.

For traces, install Tempo and apply `sample-traces.yaml`; the telemetrygen workload emits demo spans through Alloy and is not application auto-instrumentation. For Istio, review/install `istio-sidecar`, enroll a namespace, and restart its workloads to add or remove sidecars. See the [roadmap](../../docs/roadmap.md) for the remaining live acceptance checks.
