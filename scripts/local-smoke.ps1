$ErrorActionPreference = 'Stop'

go test ./...
go run ./cmd/hachigan --status
go run ./cmd/hachigan --plan local-dev
go run ./cmd/hachigan --plan local-dev --with-grafana --with-tempo
go run ./cmd/hachigan --plan istio-sidecar
