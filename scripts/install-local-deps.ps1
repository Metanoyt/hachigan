param([switch]$StartDocker)

$ErrorActionPreference = 'Stop'
$manifest = Get-Content (Join-Path $PSScriptRoot 'local-dependencies.json') -Raw | ConvertFrom-Json

$required = @(
    @{ Command = 'go'; Package = 'golang'; VersionKey = 'go' },
    @{ Command = 'docker'; Package = 'docker-desktop'; VersionKey = 'dockerDesktop' },
    @{ Command = 'k3d'; Package = 'k3d'; VersionKey = 'k3d' },
    @{ Command = 'kubectl'; Package = 'kubernetes-cli'; VersionKey = 'kubectl' },
    @{ Command = 'helm'; Package = 'kubernetes-helm'; VersionKey = 'helm' },
    @{ Command = 'gpg'; Package = 'gnupg'; VersionKey = 'gnupg' }
)
$missingPackages = @()
foreach ($tool in $required) {
    $present = [bool](Get-Command $tool.Command -ErrorAction SilentlyContinue)
    if ($tool.Command -eq 'docker' -and -not (Test-Path 'C:\Program Files\Docker\Docker\Docker Desktop.exe')) {
        $present = $false
    }
    if (-not $present) {
        $version = $manifest.tools.($tool.VersionKey)
        $missingPackages += @{ Name = $tool.Package; Version = $version }
    }
}
if ($missingPackages.Count -gt 0) {
    if (-not (Get-Command choco -ErrorAction SilentlyContinue)) {
        throw "Missing tools: $($missingPackages -join ', '). Install Chocolatey or add the tools to PATH, then rerun this setup."
    }
    $identity = [Security.Principal.WindowsIdentity]::GetCurrent()
    $principal = [Security.Principal.WindowsPrincipal]::new($identity)
    if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
        throw "Missing local packages: $((@($missingPackages | ForEach-Object { $_.Name })) -join ', '). Rerun this script from an Administrator PowerShell window."
    }
    Write-Output "Installing local development packages: $((@($missingPackages | ForEach-Object { $_.Name })) -join ', ')"
    foreach ($package in $missingPackages) {
        if ($package.Version -eq 'latest') {
            choco install $package.Name --yes --no-progress
        } else {
            choco install $package.Name --version $package.Version --yes --no-progress
        }
        if ($LASTEXITCODE -ne 0) { throw "Chocolatey failed to install $($package.Name). Rerun from an Administrator PowerShell window if package access was denied." }
    }
}

$plugins = helm plugin list
if ($LASTEXITCODE -ne 0) { throw 'Unable to list Helm plugins.' }
if ($plugins -match '(?im)^diff\s') {
    Write-Output 'Helm Diff is already installed.'
} else {
    $keyDir = Join-Path $env:TEMP 'hachigan-helm-diff-key'
    $publicKey = Join-Path $env:TEMP 'hachigan-helm-diff.asc'
    $keyring = Join-Path $env:TEMP 'hachigan-helm-diff.gpg'
    New-Item -ItemType Directory -Force -Path $keyDir | Out-Null
    curl.exe --fail --location --silent --show-error $manifest.helmDiff.signingKeyUrl --output $publicKey
    if ($LASTEXITCODE -ne 0) { throw 'Could not download the Helm Diff signing key.' }
    gpg --homedir $keyDir --batch --import $publicKey
    if ($LASTEXITCODE -ne 0) { throw 'Could not import the Helm Diff signing key.' }
    $fingerprints = gpg --homedir $keyDir --with-colons --fingerprint
    $expected = [regex]::Escape($manifest.helmDiff.signingKeyFingerprint)
    if (-not ($fingerprints -match "^fpr:::::::::$expected(:|`$)")) {
        throw 'The imported Helm Diff signing key fingerprint did not match the pinned value.'
    }
    gpg --homedir $keyDir --batch --output $keyring --export $manifest.helmDiff.signingKeyFingerprint
    if ($LASTEXITCODE -ne 0) { throw 'Could not export the verified Helm Diff keyring.' }
    $asset = "https://github.com/databus23/helm-diff/releases/download/$($manifest.helmDiff.releaseTag)/$($manifest.helmDiff.windowsAsset)"
    helm plugin install $asset --keyring $keyring
    if ($LASTEXITCODE -ne 0) { throw 'Verified Helm Diff plugin installation failed.' }
}

if ($StartDocker) {
    $dockerReady = $false
    try {
        docker info --format '{{.ServerVersion}}' | Out-Null
        $dockerReady = $LASTEXITCODE -eq 0
    } catch {}
    if (-not $dockerReady) {
        Write-Output 'Starting Docker Desktop before local cluster setup.'
        docker desktop start
        if ($LASTEXITCODE -ne 0) { throw 'Docker Desktop did not start.' }
    }
    docker info --format '{{.ServerVersion}}'
    if ($LASTEXITCODE -ne 0) { throw 'Docker Desktop started but the engine is not ready.' }
}

Write-Output 'Local development dependencies are ready.'
