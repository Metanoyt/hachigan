# Local k3d demo

The supported demo cluster is `k3d-hachigan`. It includes sample Deployment, StatefulSet, DaemonSet, and Service resources for Hachigan's inventory and troubleshooting views.

```sh
make local-cluster-up       # create the cluster and apply sample workloads
make run                    # start Hachigan
make local-sample-apply     # reapply sample workloads
make local-cluster-down     # delete the demo cluster
```

The cluster bootstrap does not install observability components. Review and install the optional local stack with `go run ./cmd/hachigan --plan local-dev` and `--install local-dev`; Grafana and Tempo can be selected with `--with-grafana` and `--with-tempo`. See the [root README](../../README.md) for setup, enrollment, and customization commands.

For traces, install Tempo and apply `sample-traces.yaml`; the telemetrygen workload emits demo spans through Alloy and is not application auto-instrumentation. For Istio, review/install `istio-sidecar`, enroll a namespace, and restart its workloads to add or remove sidecars. See the [roadmap](../../docs/roadmap.md) for the remaining live acceptance checks.
