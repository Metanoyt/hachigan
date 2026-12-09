APP := hachigan
LOCAL_CLUSTER := hachigan
GOCACHE ?= $(CURDIR)/.gocache

.PHONY: build run test fmt lint local-deps-install local-cluster-up local-cluster-down local-sample-apply local-smoke local-benchmark

build:
	set GOCACHE=$(GOCACHE)&& go build -buildvcs=false -o bin/$(APP) ./cmd/hachigan

run:
	set GOCACHE=$(GOCACHE)&& go run -buildvcs=false ./cmd/hachigan

test:
	set GOCACHE=$(GOCACHE)&& go test ./...

fmt:
	go fmt ./...

lint:
	@echo "lint placeholder: install golangci-lint or wire project linting in a later phase"

local-deps-install:
	powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/install-local-deps.ps1

local-cluster-up:
	powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/up-local-cluster.ps1

local-sample-apply:
	kubectl apply -f deploy/local/sample-workloads.yaml

# Repeatable, read-only acceptance smoke against the documented k3d target.
local-smoke:
	powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/local-smoke.ps1

# Measure the Kubernetes inventory path on the documented local cluster.
local-benchmark:
	powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/benchmark-local.ps1

local-cluster-down:
	k3d cluster delete $(LOCAL_CLUSTER)

