package orchestrator

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hachigan/hachigan/internal/domain"
	"github.com/hachigan/hachigan/internal/gitops"
	"github.com/hachigan/hachigan/internal/observability"
	"github.com/hachigan/hachigan/internal/operations"
	"github.com/hachigan/hachigan/internal/providers/kubernetes"
)

type fakeProvider struct{}

func (fakeProvider) ClusterSummary(context.Context) (domain.ClusterSummary, error) {
	return domain.ClusterSummary{ContextName: "k3d-hachigan", NamespaceCount: 1, WorkloadCount: 2, ServiceCount: 1}, nil
}
func (fakeProvider) Namespaces(context.Context) ([]string, error) { return []string{"default"}, nil }
func (fakeProvider) Workloads(context.Context) ([]domain.Workload, error) {
	return []domain.Workload{
		{Name: "api", Namespace: "default", Kind: "Deployment", Desired: 2, Ready: 2, Health: domain.HealthOK},
		{Name: "worker", Namespace: "default", Kind: "Deployment", Desired: 1, Ready: 0, Health: domain.HealthCritical},
	}, nil
}
func (fakeProvider) Services(context.Context) ([]domain.Service, error) {
	return []domain.Service{{Name: "api", Namespace: "default", Type: "ClusterIP"}}, nil
}
func (fakeProvider) Applications(context.Context) ([]domain.Application, error) {
	return []domain.Application{{
		Name:      "api",
		Namespace: "default",
		Health:    domain.HealthOK,
		Workloads: []domain.WorkloadRef{{Name: "api", Namespace: "default", Kind: "Deployment"}},
		Services:  []domain.ServiceRef{{Name: "api", Namespace: "default"}},
	}}, nil
}
func (f fakeProvider) Snapshot(ctx context.Context) (kubernetes.Snapshot, error) {
	summary, _ := f.ClusterSummary(ctx)
	namespaces, _ := f.Namespaces(ctx)
	workloads, _ := f.Workloads(ctx)
	services, _ := f.Services(ctx)
	apps, _ := f.Applications(ctx)
	return kubernetes.Snapshot{Summary: summary, Namespaces: namespaces, Workloads: workloads, Services: services, Apps: apps}, nil
}

type fakeOperationsProvider struct{}

func (fakeOperationsProvider) CanI(context.Context, string, string, string, string, string) (operations.AccessReview, error) {
	return operations.AccessReview{Allowed: true}, nil
}

func (fakeOperationsProvider) RolloutStatus(_ context.Context, target operations.Target) (operations.RolloutStatus, error) {
	return operations.RolloutStatus{Target: target, Desired: 2, Updated: 2, Ready: 2, Complete: true, Message: "rollout complete"}, nil
}

func (fakeOperationsProvider) RolloutRestart(context.Context, operations.Target) error { return nil }

func (fakeOperationsProvider) Scale(context.Context, operations.Target, int) error { return nil }

type fakeGitOpsProvider struct{}

func (fakeGitOpsProvider) Applications(context.Context) ([]gitops.Application, error) {
	return []gitops.Application{{Name: "api", DestinationNS: "default", Sync: gitops.SyncSynced, Health: gitops.HealthHealthy}}, nil
}

func TestOverviewIncludesProblematicWorkloads(t *testing.T) {
	view, err := New(fakeProvider{}).Overview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(view.ProblematicWorkloads) != 1 || view.ProblematicWorkloads[0].Name != "worker" {
		t.Fatalf("unexpected problematic workloads: %#v", view.ProblematicWorkloads)
	}
}

func TestApplicationDetailFiltersRefs(t *testing.T) {
	view, err := New(fakeProvider{}).ApplicationDetail(context.Background(), "default", "api")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Workloads) != 1 || len(view.Services) != 1 {
		t.Fatalf("unexpected detail view: %#v", view)
	}
}

func TestApplicationDetailIncludesRolloutStatusesWhenOperationsConfigured(t *testing.T) {
	orch := NewWithOperations(fakeProvider{}, observability.Service{}, operations.NewService(fakeOperationsProvider{}))
	view, err := orch.ApplicationDetail(context.Background(), "default", "api")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Rollouts) != 1 || !view.Rollouts[0].Complete || view.Rollouts[0].Target.Name != "api" {
		t.Fatalf("rollouts=%#v", view.Rollouts)
	}
}

func TestApplicationDetailIncludesGitOpsSnapshotWhenConfigured(t *testing.T) {
	orch := NewFull(fakeProvider{}, observability.Service{}, operations.Service{}, gitops.NewService(fakeGitOpsProvider{}))
	view, err := orch.ApplicationDetail(context.Background(), "default", "api")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.GitOps.Applications) != 1 || view.GitOps.Applications[0].Name != "api" {
		t.Fatalf("gitops=%#v", view.GitOps)
	}
}

type concurrentMetricsProvider struct {
	active atomic.Int32
	max    atomic.Int32
	calls  atomic.Int32
}

func (p *concurrentMetricsProvider) ApplicationMetrics(context.Context, observability.ApplicationRequest) ([]observability.MetricValue, string, error) {
	active := p.active.Add(1)
	defer p.active.Add(-1)
	p.calls.Add(1)
	for current := p.max.Load(); active > current; current = p.max.Load() {
		if p.max.CompareAndSwap(current, active) {
			break
		}
	}
	time.Sleep(5 * time.Millisecond)
	return nil, "test", nil
}

func TestDashboardInventorySkipsTelemetryAndObservabilityIsBounded(t *testing.T) {
	metrics := &concurrentMetricsProvider{}
	service := observability.NewService(metrics, nil, time.Minute)
	orch := New(fakeProvider{}, service)
	if _, _, _, err := orch.DashboardInventory(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := metrics.calls.Load(); got != 0 {
		t.Fatalf("DashboardInventory made %d telemetry calls, want 0", got)
	}

	apps := make([]domain.Application, 32)
	for i := range apps {
		apps[i] = domain.Application{Name: fmt.Sprintf("app-%02d", i), Namespace: "demo"}
	}
	view := orch.ObservabilityFromApps(context.Background(), apps)
	if len(view.Applications) != len(apps) {
		t.Fatalf("got %d observability rows, want %d", len(view.Applications), len(apps))
	}
	for i, row := range view.Applications {
		if row.Application.Name != apps[i].Name {
			t.Fatalf("row %d is %q, want %q", i, row.Application.Name, apps[i].Name)
		}
	}
	if got := metrics.calls.Load(); got != int32(len(apps)) {
		t.Fatalf("got %d telemetry calls, want %d", got, len(apps))
	}
	if got := metrics.max.Load(); got < 2 || got > 8 {
		t.Fatalf("observability concurrency peaked at %d, want between 2 and 8", got)
	}
}
