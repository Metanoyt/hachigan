package orchestrator

import (
	"context"
	"fmt"
	"sync"

	"github.com/hachigan/hachigan/internal/domain"
	"github.com/hachigan/hachigan/internal/gitops"
	"github.com/hachigan/hachigan/internal/observability"
	"github.com/hachigan/hachigan/internal/operations"
	"github.com/hachigan/hachigan/internal/providers/kubernetes"
)

type Orchestrator struct {
	provider kubernetes.Provider
	obs      observability.Service
	ops      operations.Service
	gitops   gitops.Service
}

// New is the constructor for Orchestrator.
// Inputs:
//   - provider: the Kubernetes provider client wrapper
//
// Outputs:
//   - Orchestrator: the initialized orchestrator object
func New(provider kubernetes.Provider, services ...observability.Service) Orchestrator {
	var obs observability.Service
	if len(services) > 0 {
		obs = services[0]
	}
	return Orchestrator{provider: provider, obs: obs}
}

func NewWithOperations(provider kubernetes.Provider, obs observability.Service, ops operations.Service) Orchestrator {
	return Orchestrator{provider: provider, obs: obs, ops: ops}
}

func NewFull(provider kubernetes.Provider, obs observability.Service, ops operations.Service, gitopsService gitops.Service) Orchestrator {
	return Orchestrator{provider: provider, obs: obs, ops: ops, gitops: gitopsService}
}

// Overview retrieves cluster status summary and lists unhealthy workloads.
// Inputs:
//   - ctx: context for cancellation/timeouts
//
// Outputs:
//   - OverviewView: details including resource counts and unhealthy workloads
//   - error: any error from snapshot retrieval
func (o Orchestrator) Overview(ctx context.Context) (OverviewView, error) {
	snapshot, err := o.provider.Snapshot(ctx)
	if err != nil {
		return OverviewView{}, err
	}
	return OverviewView{Summary: snapshot.Summary, ProblematicWorkloads: problematicWorkloads(snapshot.Workloads)}, nil
}

// Applications retrieves all logical application boundaries.
// Inputs:
//   - ctx: context for cancellation/timeouts
//
// Outputs:
//   - ApplicationsView: list of applications
//   - error: any error from application querying
func (o Orchestrator) Applications(ctx context.Context) (ApplicationsView, error) {
	apps, err := o.provider.Applications(ctx)
	if err != nil {
		return ApplicationsView{}, err
	}
	return ApplicationsView{Applications: apps}, nil
}

// ApplicationDetail retrieves detailed resource connections for a specific application.
// Inputs:
//   - ctx: context for cancellation/timeouts
//   - namespace: target namespace of the application
//   - name: target name of the application
//
// Outputs:
//   - ApplicationDetailView: matching app metadata and its filtered workloads and services
//   - error: if the app is not found or querying fails
func (o Orchestrator) ApplicationDetail(ctx context.Context, namespace, name string) (ApplicationDetailView, error) {
	apps, err := o.provider.Applications(ctx)
	if err != nil {
		return ApplicationDetailView{}, err
	}
	workloads, err := o.provider.Workloads(ctx)
	if err != nil {
		return ApplicationDetailView{}, err
	}
	services, err := o.provider.Services(ctx)
	if err != nil {
		return ApplicationDetailView{}, err
	}

	for _, app := range apps {
		if app.Namespace == namespace && app.Name == name {
			return ApplicationDetailView{
				Application:   app,
				Workloads:     filterWorkloads(workloads, app.Workloads),
				Services:      filterServices(services, app.Services),
				Observability: o.obs.ApplicationSnapshot(ctx, app),
				Rollouts:      o.rolloutStatuses(ctx, app.Workloads),
				GitOps:        o.gitops.ApplicationSnapshot(ctx, app),
			}, nil
		}
	}
	return ApplicationDetailView{}, fmt.Errorf("application %s/%s not found", namespace, name)
}

// ClusterInventory fetches all namespaces, workloads, and services.
// Inputs:
//   - ctx: context for cancellation/timeouts
//
// Outputs:
//   - ClusterInventoryView: struct containing the inventory lists
//   - error: any error from snapshot retrieval
func (o Orchestrator) ClusterInventory(ctx context.Context) (ClusterInventoryView, error) {
	snapshot, err := o.provider.Snapshot(ctx)
	if err != nil {
		return ClusterInventoryView{}, err
	}
	return ClusterInventoryView{Namespaces: snapshot.Namespaces, Workloads: snapshot.Workloads, Services: snapshot.Services}, nil
}

// Dashboard fetches overview, applications list, and cluster inventories concurrently.
// Inputs:
//   - ctx: context for cancellation/timeouts
//
// Outputs:
//   - OverviewView: summary and unhealthy workloads
//   - ApplicationsView: list of applications
//   - ClusterInventoryView: full inventory listing
//   - error: any error from snapshot retrieval
func (o Orchestrator) Dashboard(ctx context.Context) (OverviewView, ApplicationsView, ClusterInventoryView, ObservabilityView, error) {
	overview, apps, cluster, err := o.DashboardInventory(ctx)
	if err != nil {
		return OverviewView{}, ApplicationsView{}, ClusterInventoryView{}, ObservabilityView{}, err
	}
	return overview, apps, cluster, o.ObservabilityFromApps(ctx, apps.Applications), nil
}

// DashboardInventory loads the Kubernetes data needed by the Overview,
// Applications, and Cluster screens without waiting for optional telemetry
// providers. The UI loads observability only when that screen is requested.
func (o Orchestrator) DashboardInventory(ctx context.Context) (OverviewView, ApplicationsView, ClusterInventoryView, error) {
	snapshot, err := o.provider.Snapshot(ctx)
	if err != nil {
		return OverviewView{}, ApplicationsView{}, ClusterInventoryView{}, err
	}
	overview := OverviewView{Summary: snapshot.Summary, ProblematicWorkloads: problematicWorkloads(snapshot.Workloads)}
	apps := ApplicationsView{Applications: snapshot.Apps}
	cluster := ClusterInventoryView{Namespaces: snapshot.Namespaces, Workloads: snapshot.Workloads, Services: snapshot.Services}
	return overview, apps, cluster, nil
}

func (o Orchestrator) ObservabilityFromApps(ctx context.Context, apps []domain.Application) ObservabilityView {
	view := ObservabilityView{Applications: make([]ApplicationObservability, 0, len(apps))}
	if len(apps) == 0 {
		return view
	}
	const workers = 8
	jobs := make(chan int)
	results := make([]ApplicationObservability, len(apps))
	var wg sync.WaitGroup
	for range min(workers, len(apps)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				app := apps[index]
				results[index] = ApplicationObservability{Application: app, Snapshot: o.obs.ApplicationSnapshot(ctx, app)}
			}
		}()
	}
	for index := range apps {
		jobs <- index
	}
	close(jobs)
	wg.Wait()
	view.Applications = results
	return view
}

func (o Orchestrator) RolloutStatus(ctx context.Context, ref domain.WorkloadRef) (operations.RolloutStatus, error) {
	return o.ops.RolloutStatus(ctx, ref)
}

func (o Orchestrator) RolloutRestart(ctx context.Context, ref domain.WorkloadRef) (operations.Result, error) {
	return o.ops.RolloutRestart(ctx, ref)
}

func (o Orchestrator) Scale(ctx context.Context, ref domain.WorkloadRef, replicas int) (operations.Result, error) {
	return o.ops.Scale(ctx, ref, replicas)
}

func (o Orchestrator) rolloutStatuses(ctx context.Context, refs []domain.WorkloadRef) []operations.RolloutStatus {
	if !o.ops.Enabled() {
		return nil
	}
	statuses := make([]operations.RolloutStatus, 0, len(refs))
	for _, ref := range refs {
		status, err := o.ops.RolloutStatus(ctx, ref)
		if err != nil {
			status = operations.RolloutStatus{Target: operations.Target{Namespace: ref.Namespace, Name: ref.Name, Kind: ref.Kind}, Message: err.Error()}
		}
		statuses = append(statuses, status)
	}
	return statuses
}

// problematicWorkloads filters out up to 5 unhealthy workloads.
// Inputs:
//   - workloads: slice of all workloads
//
// Outputs:
//   - []domain.Workload: up to 5 warning or critical workloads
func problematicWorkloads(workloads []domain.Workload) []domain.Workload {
	problematic := make([]domain.Workload, 0)
	for _, workload := range workloads {
		if workload.Health == domain.HealthWarning || workload.Health == domain.HealthCritical {
			problematic = append(problematic, workload)
		}
		if len(problematic) == 5 {
			break
		}
	}
	return problematic
}

// filterWorkloads filters workloads matching references.
// Inputs:
//   - all: slice of all workloads in the cluster
//   - refs: workload references associated with an application
//
// Outputs:
//   - []domain.Workload: workloads that match the references
func filterWorkloads(all []domain.Workload, refs []domain.WorkloadRef) []domain.Workload {
	wanted := map[string]struct{}{}
	for _, ref := range refs {
		wanted[ref.Namespace+"/"+ref.Kind+"/"+ref.Name] = struct{}{}
	}
	out := make([]domain.Workload, 0, len(refs))
	for _, workload := range all {
		if _, ok := wanted[workload.Namespace+"/"+workload.Kind+"/"+workload.Name]; ok {
			out = append(out, workload)
		}
	}
	return out
}

// filterServices filters services matching references.
// Inputs:
//   - all: slice of all services in the cluster
//   - refs: service references associated with an application
//
// Outputs:
//   - []domain.Service: services that match the references
func filterServices(all []domain.Service, refs []domain.ServiceRef) []domain.Service {
	wanted := map[string]struct{}{}
	for _, ref := range refs {
		wanted[ref.Namespace+"/"+ref.Name] = struct{}{}
	}
	out := make([]domain.Service, 0, len(refs))
	for _, service := range all {
		if _, ok := wanted[service.Namespace+"/"+service.Name]; ok {
			out = append(out, service)
		}
	}
	return out
}
