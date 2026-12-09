param(
    [ValidateRange(1, 100)]
    [int]$Samples = 7,
    [ValidateRange(0, 10)]
    [int]$WarmupRuns = 1
)

$ErrorActionPreference = 'Stop'
$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$env:GOCACHE = Join-Path $repoRoot '.gocache'

$context = kubectl config current-context 2>$null
if ($LASTEXITCODE -ne 0 -or $context -ne 'k3d-hachigan') {
    throw "Select the k3d-hachigan context before benchmarking (current: $context)."
}
$nodes = kubectl get nodes --no-headers 2>$null
if ($LASTEXITCODE -ne 0 -or $nodes.Count -eq 0 -or $nodes -match '\sNotReady\s') {
    throw 'The k3d-hachigan API or one or more nodes are not ready.'
}

$binDir = Join-Path $repoRoot 'bin'
New-Item -ItemType Directory -Force -Path $binDir | Out-Null
$binary = Join-Path $binDir 'hachigan-benchmark.exe'
Push-Location $repoRoot
try {
    go build -buildvcs=false -o $binary ./cmd/hachigan
    if ($LASTEXITCODE -ne 0) { throw 'Could not build Hachigan for the local benchmark.' }
} finally {
    Pop-Location
}

function Invoke-StatusSample {
    $timer = [System.Diagnostics.Stopwatch]::StartNew()
    $output = & $binary --status 2>&1
    $exitCode = $LASTEXITCODE
    $timer.Stop()
    if ($exitCode -ne 0) {
        $output
        throw "Status sample failed with exit code $exitCode."
    }
    if (-not ($output -match 'Kubernetes context: k3d-hachigan') -or -not ($output -match 'Namespaces \(\d+\):')) {
        $output
        throw 'Status sample did not return a valid cluster inventory.'
    }
    return $timer.Elapsed.TotalMilliseconds
}

for ($i = 0; $i -lt $WarmupRuns; $i++) {
    [void](Invoke-StatusSample)
}

$times = @()
for ($i = 0; $i -lt $Samples; $i++) {
    $times += Invoke-StatusSample
}
$sorted = @($times | Sort-Object)
if ($sorted.Count % 2 -eq 1) {
    $median = $sorted[[int][math]::Floor($sorted.Count / 2)]
} else {
    $middle = [int]($sorted.Count / 2)
    $median = ($sorted[$middle - 1] + $sorted[$middle]) / 2
}

Write-Output ("Inventory samples (ms): {0}" -f (($times | ForEach-Object { '{0:N1}' -f $_ }) -join ', '))
Write-Output ("Median: {0:N1} ms; min: {1:N1} ms; max: {2:N1} ms; samples: {3}; warmups: {4}" -f $median, $sorted[0], $sorted[-1], $Samples, $WarmupRuns)
