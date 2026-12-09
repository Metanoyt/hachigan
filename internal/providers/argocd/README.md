# ArgoCD provider

ArgoCD application discovery is an optional, read-only integration through its HTTP API. ArgoCD sync and richer GitOps management are not currently supported; see the [roadmap](../../../docs/roadmap.md) for app goals and open checks.

Supported:

- `GET /api/v1/applications`
- Optional bearer token authentication
- Application sync status
- Application health status
- Git source repository, path, target revision, and deployed revision
- Destination server and namespace

Not currently supported:

- Sync operations
- Refresh operations
- Browser or SSO login
- Kubernetes secret discovery
- App-of-apps tree expansion
- Multi-source rendering beyond showing the first source

Configure with:

```yaml
gitops:
  argocdEndpoint: https://argocd.example.com
  requestTimeout: 5s
```

Provide credentials only through `HACHIGAN_ARGOCD_TOKEN`; config files containing `argocdToken` are rejected. Remote token-authenticated endpoints must use HTTPS. HTTP is allowed for loopback development endpoints such as `localhost`.
