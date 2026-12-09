package orchestrator

import (
	"context"
	"testing"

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
