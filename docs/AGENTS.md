# Project documentation

Keep documentation aligned with the shipped code and observed evidence.

- README describes supported user workflows; architecture describes stable layer boundaries; roadmap separates source completion from live acceptance; live-validation records sanitized commands/results.
- Mark security claims as source-level, locally validated, or still unverified. Never imply shared-cluster or production readiness from disposable k3d checks.
- Do not include credentials, raw sensitive log payloads, or private endpoint tokens in examples/evidence.
- Update relevant cross-links when adding or renaming a guide.
- Repository skills live under `docs/skills/<skill-name>/SKILL.md`; keep them actionable and update them when the dashboard workflow or supported artifact format changes.
