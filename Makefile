APP := hachigan
LOCAL_CLUSTER := hachigan
GOCACHE ?= $(CURDIR)/.gocache

.PHONY: build run test fmt lint local-cluster-up local-cluster-down local-sample-apply local-smoke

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

local-cluster-up:
	k3d cluster create $(LOCAL_CLUSTER) --agents 1 --wait
	kubectl config use-context k3d-$(LOCAL_CLUSTER)
	kubectl apply -f deploy/local/sample-workloads.yaml

local-sample-apply:
	kubectl apply -f deploy/local/sample-workloads.yaml

# Repeatable, read-only acceptance smoke against the documented k3d target (Unix).
local-smoke:
	go test ./...
	go run ./cmd/hachigan --status
	go run ./cmd/hachigan --plan local-dev
	go run ./cmd/hachigan --plan local-dev --with-grafana --with-tempo
	go run ./cmd/hachigan --plan istio-sidecar

local-cluster-down:
	k3d cluster delete $(LOCAL_CLUSTER)

