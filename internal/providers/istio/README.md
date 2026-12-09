# Istio integration

Istio is optional. `--plan istio-sidecar` previews the sidecar control plane, and `--install istio-sidecar` applies it after confirmation. Hachigan does not install ingress gateways or ambient mode. Enroll and inspect namespaces with `--enable-mesh-for`, `--mesh-scope-status`, and `--disable-mesh-for`; enrollment changes only `istio-injection=enabled`. Existing pods need to be restarted after enabling injection and restarted again after disabling to remove proxies. `--mesh-inventory` lists discovered Istio virtual services, destination rules, gateways, service entries, telemetry policies, and security policies.

When an explicit Prometheus endpoint is configured, application detail queries the separate Istio mesh signals from `istio_requests_total` using destination namespace/app labels. Those proxy signals do not count as application instrumentation or distributed traces. The [roadmap](../../../docs/roadmap.md) tracks live k3d acceptance.
