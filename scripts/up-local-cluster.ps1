$ErrorActionPreference = 'Stop'

& (Join-Path $PSScriptRoot 'install-local-deps.ps1') -StartDocker
if ($LASTEXITCODE -ne 0) { throw 'Local dependency/runtime preflight failed.' }

$clusters = k3d cluster list --no-headers 2>$null
if ($LASTEXITCODE -ne 0) { throw 'Could not inspect existing k3d clusters.' }
if ($clusters -match '^hachigan\s') {
    k3d cluster start hachigan --wait
} else {
    k3d cluster create hachigan --agents 1 --wait
}
if ($LASTEXITCODE -ne 0) { throw 'Could not start the hachigan k3d cluster.' }

kubectl config use-context k3d-hachigan
if ($LASTEXITCODE -ne 0) { throw 'Could not select k3d-hachigan context.' }
kubectl apply -f (Join-Path $PSScriptRoot '..\deploy\local\sample-workloads.yaml')
if ($LASTEXITCODE -ne 0) { throw 'Could not apply local sample workloads.' }

kubectl get nodes
