# Developer scripts

PowerShell scripts automate local dependency installation, disposable k3d setup, read-only smoke checks, and performance sampling.

- Make target cluster/context and destructive effects explicit. Never silently delete or mutate an arbitrary cluster.
- Keep `local-cluster-up` (cluster and demo workloads), `local-observability-up` (confirmed backend install), and `local-test-env-up` (combined setup) behavior explicit in Makefile and README.
- Keep smoke checks read-only and separate from acceptance actions that install, enroll, or remove resources.
- Avoid echoing credentials. Check external command exit codes and emit actionable failures.
- Update Makefile targets and docs when script names, prerequisites, or behavior change.
