$ErrorActionPreference = 'Stop'

$dockerReady = $false
try {
    docker info --format '{{.ServerVersion}}' | Out-Null
    $dockerReady = $LASTEXITCODE -eq 0
} catch {}

$contextReady = $false
$clusterReady = $false
try {
    $context = kubectl config current-context 2>$null
    $contextReady = ($LASTEXITCODE -eq 0 -and $context -eq 'k3d-hachigan')
    if ($contextReady) {
        $nodes = kubectl get nodes --no-headers 2>$null
        $clusterReady = ($LASTEXITCODE -eq 0 -and $nodes.Count -gt 0 -and -not ($nodes -match '\sNotReady\s'))
    }
} catch {}

$diffReady = $false
try {
    $plugins = helm plugin list
    $diffReady = ($LASTEXITCODE -eq 0 -and $plugins -match '(?i)\bdiff\b')
} catch {}

Write-Output "Preflight: Docker=$dockerReady; k3d-hachigan context=$contextReady; cluster API/nodes=$clusterReady; Helm Diff=$diffReady"

go test ./...

New-Item -ItemType Directory -Force -Path .\bin | Out-Null
go build -buildvcs=false -o .\bin\hachigan.exe .\cmd\hachigan
$hachigan = Resolve-Path .\bin\hachigan.exe

function Invoke-SmokeCheck {
    param([string]$Label, [string[]]$Arguments, [string]$Expected)
    $output = & $hachigan @Arguments 2>&1
    if ($LASTEXITCODE -ne 0) {
        $output
        throw "$Label failed with exit code $LASTEXITCODE"
    }
    if ($Expected -and -not ($output -match [regex]::Escape($Expected))) {
        $output
        throw "$Label did not include expected marker: $Expected"
    }
    Write-Output "PASS: $Label"
    if ($Label -eq 'setup status') {
        $output | Where-Object { $_ -match '^(Kubernetes context:|Inventory:|  (Prometheus|Loki|Alloy|Istio|Grafana|Tempo):)' }
    }
}

Invoke-SmokeCheck 'setup status' @('--status') 'Observability:'
Invoke-SmokeCheck 'local-dev plan' @('--plan', 'local-dev') 'Preview only'
Invoke-SmokeCheck 'full optional local-dev plan' @('--plan', 'local-dev', '--with-grafana', '--with-tempo') 'Preview only'
Invoke-SmokeCheck 'Istio plan' @('--plan', 'istio-sidecar') 'Preview only'

if ($dockerReady -and $contextReady -and $clusterReady -and $diffReady) {
    Write-Output 'Live validation prerequisites: READY (Docker, k3d-hachigan context, Helm Diff).'
} else {
    Write-Output 'Live validation prerequisites: BLOCKED.'
    Write-Output "  Docker daemon available: $dockerReady"
    Write-Output "  Active context is k3d-hachigan: $contextReady"
    Write-Output "  Cluster API and nodes ready: $clusterReady"
    Write-Output "  Helm Diff installed: $diffReady"
    Write-Output '  Read-only smoke completed; see docs/live-validation.md for cluster acceptance steps.'
}
